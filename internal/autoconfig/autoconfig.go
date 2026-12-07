package autoconfig

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/publicsuffix"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

// The outcomes FindServers reports.
var (
	ErrNotFound       = errors.New("no mail servers found for this address")
	ErrMicrosoftOAuth = errors.New("the address needs Sign in with Microsoft")
)

var (
	errNoConfig  = errors.New("no usable config")
	errNoRecords = errors.New("no records")
)

const (
	// findTimeout bounds a whole search, so the person never waits long before typing
	// the servers in.
	findTimeout = 15 * time.Second
	// lookupTimeout bounds one request or DNS query.
	lookupTimeout = 4 * time.Second
	// maxConfigBytes is far above any real config file.
	maxConfigBytes = 1 << 20
)

const ispdbURL = "https://autoconfig.thunderbird.net/v1.1/"

// HTTPClient sends the requests for config files.
type HTTPClient interface {
	Do(req *http.Request) (*http.Response, error)
}

// Resolver looks up DNS records.
type Resolver interface {
	LookupSRV(ctx context.Context, service, proto, name string) (string, []*net.SRV, error)
	LookupMX(ctx context.Context, name string) ([]*net.MX, error)
}

// Finder finds the mail servers of an address.
type Finder struct {
	httpClient HTTPClient
	resolver   Resolver
}

// HTTPSOnlyRedirect refuses a redirect away from HTTPS, so a config file is never read
// over plain HTTP. Set it as the CheckRedirect of the Finder's http.Client.
func HTTPSOnlyRedirect(req *http.Request, via []*http.Request) error {
	if req.URL.Scheme != "https" {
		return fmt.Errorf("redirect to %s refused: only https is followed", req.URL.Scheme)
	}

	if len(via) >= maxRedirects {
		return fmt.Errorf("stopped after %d redirects", maxRedirects)
	}

	return nil
}

// maxRedirects is the limit net/http applies by default.
const maxRedirects = 10

// New creates a Finder.
func New(httpClient HTTPClient, resolver Resolver) *Finder {
	return &Finder{
		httpClient: httpClient,
		resolver:   resolver,
	}
}

// address is an email address split at its @.
type address struct {
	email  string
	local  string
	domain string
}

// domainPattern keeps a domain safe to put in a URL and a DNS name.
var domainPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

func parseAddress(email string) (address, error) {
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email {
		return address{}, fmt.Errorf("email %q is not an email address", email)
	}

	local, domainPart, _ := strings.Cut(email, "@")
	domainPart = strings.ToLower(domainPart)
	if !domainPattern.MatchString(domainPart) {
		return address{}, fmt.Errorf("email %q has a domain servers cannot be looked up for: %w", email, ErrNotFound)
	}

	return address{email: email, local: local, domain: domainPart}, nil
}

type lookupResult struct {
	servers domain.MailServers
	err     error
}

// FindServers finds the IMAP and SMTP servers of email. Known providers come from a
// table with no network call. Otherwise it asks, in this order of trust, the domain's
// own config file, the shared database of providers, the domain's SRV records, and the
// provider its MX record names; it asks them all at once and takes the most trusted
// answer. It returns ErrNotFound when none answers, and ErrMicrosoftOAuth for an address
// whose servers only take Sign in with Microsoft.
func (f *Finder) FindServers(ctx context.Context, email string) (domain.MailServers, error) {
	addr, err := parseAddress(email)
	if err != nil {
		return domain.MailServers{}, fmt.Errorf("parse address: %w", err)
	}

	if servers, ok := presetServers(addr, domain.ServerSourcePreset); ok {
		return servers, nil
	}

	if isMicrosoftConsumerDomain(addr.domain) {
		return domain.MailServers{}, ErrMicrosoftOAuth
	}

	findCtx, cancel := context.WithTimeout(ctx, findTimeout)
	defer cancel()

	lookups := []func(context.Context, address) (domain.MailServers, error){
		f.lookupDomainConfig,
		f.lookupISPDB,
		f.lookupSRV,
		f.lookupMX,
	}

	results := make([]chan lookupResult, len(lookups))
	for i, lookup := range lookups {
		results[i] = make(chan lookupResult, 1)
		go func() {
			servers, err := lookup(findCtx, addr)
			results[i] <- lookupResult{servers: servers, err: err}
		}()
	}

	for _, result := range results {
		r := <-result
		if r.err != nil {
			if errors.Is(r.err, ErrMicrosoftOAuth) {
				return domain.MailServers{}, ErrMicrosoftOAuth
			}

			continue
		}

		if isMicrosoftHost(r.servers.IMAPHost) {
			return domain.MailServers{}, ErrMicrosoftOAuth
		}

		r.servers.Provider = domain.ProviderOfIMAPHost(r.servers.IMAPHost)

		return r.servers, nil
	}

	if err := ctx.Err(); err != nil {
		return domain.MailServers{}, fmt.Errorf("find servers: %w", err)
	}

	return domain.MailServers{}, ErrNotFound
}

// lookupDomainConfig reads the config file the domain serves itself.
func (f *Finder) lookupDomainConfig(ctx context.Context, addr address) (domain.MailServers, error) {
	urls := []string{
		"https://autoconfig." + addr.domain + "/mail/config-v1.1.xml?emailaddress=" + url.QueryEscape(addr.email),
		"https://" + addr.domain + "/.well-known/autoconfig/mail/config-v1.1.xml",
	}

	var errs []error
	for _, u := range urls {
		servers, err := f.fetchConfig(ctx, u, addr, domain.ServerSourceAutoconfig)
		if err == nil {
			return servers, nil
		}

		errs = append(errs, err)
	}

	return domain.MailServers{}, errors.Join(errs...)
}

// lookupISPDB reads the shared database of providers.
func (f *Finder) lookupISPDB(ctx context.Context, addr address) (domain.MailServers, error) {
	return f.fetchConfig(ctx, ispdbURL+addr.domain, addr, domain.ServerSourceISPDB)
}

// lookupSRV reads the domain's SRV records for IMAP and mail submission.
func (f *Finder) lookupSRV(ctx context.Context, addr address) (domain.MailServers, error) {
	imapHost, imapPort, imapTLS, err := f.lookupSRVPair(ctx, addr.domain, "imaps", "imap")
	if err != nil {
		return domain.MailServers{}, fmt.Errorf("imap: %w", err)
	}

	smtpHost, smtpPort, smtpTLS, err := f.lookupSRVPair(ctx, addr.domain, "submissions", "submission")
	if err != nil {
		return domain.MailServers{}, fmt.Errorf("submission: %w", err)
	}

	servers := domain.MailServers{
		IMAPHost:     imapHost,
		IMAPPort:     imapPort,
		IMAPSecurity: domain.IMAPSecuritySTARTTLS,
		SMTPHost:     smtpHost,
		SMTPPort:     smtpPort,
		SMTPSecurity: domain.SMTPSecuritySTARTTLS,
		Username:     addr.email,
		Source:       domain.ServerSourceSRV,
	}
	if imapTLS {
		servers.IMAPSecurity = domain.IMAPSecurityTLS
	}

	if smtpTLS {
		servers.SMTPSecurity = domain.SMTPSecurityTLS
	}

	return servers, nil
}

// lookupSRVPair asks for the TLS service first, then the STARTTLS one, and reports
// which one answered.
func (f *Finder) lookupSRVPair(ctx context.Context, domainName, tlsService, startTLSService string) (string, int, bool, error) {
	host, port, err := f.lookupSRVRecord(ctx, tlsService, domainName)
	if err == nil {
		return host, port, true, nil
	}

	host, port, err = f.lookupSRVRecord(ctx, startTLSService, domainName)
	if err != nil {
		return "", 0, false, fmt.Errorf("lookup %s or %s: %w", tlsService, startTLSService, err)
	}

	return host, port, false, nil
}

func (f *Finder) lookupSRVRecord(ctx context.Context, service, domainName string) (string, int, error) {
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()

	_, records, err := f.resolver.LookupSRV(ctx, service, "tcp", domainName)
	if err != nil {
		return "", 0, fmt.Errorf("lookup srv %s: %w", service, err)
	}

	for _, record := range records {
		host := strings.ToLower(strings.TrimSuffix(record.Target, "."))
		// A target of "." says the domain does not offer the service. DNS answers are
		// not authenticated, so a target outside the domain could take the password.
		if host == "" || record.Port == 0 || (host != domainName && !strings.HasSuffix(host, "."+domainName)) {
			continue
		}

		return host, int(record.Port), nil
	}

	return "", 0, fmt.Errorf("lookup srv %s: %w", service, errNoRecords)
}

// lookupMX finds the provider that receives the domain's mail. A domain hosted by
// Google gets Gmail's servers; another provider is asked of the shared database by its
// base domain.
func (f *Finder) lookupMX(ctx context.Context, addr address) (domain.MailServers, error) {
	mxCtx, cancel := context.WithTimeout(ctx, lookupTimeout)
	records, err := f.resolver.LookupMX(mxCtx, addr.domain)
	cancel()
	if err != nil {
		return domain.MailServers{}, fmt.Errorf("lookup mx: %w", err)
	}

	if len(records) == 0 {
		return domain.MailServers{}, fmt.Errorf("lookup mx: %w", errNoRecords)
	}

	host := strings.ToLower(strings.TrimSuffix(records[0].Host, "."))
	switch {
	case hasDomainSuffix(host, "google.com"), hasDomainSuffix(host, "googlemail.com"):
		servers, _ := presetServers(address{email: addr.email, domain: "gmail.com"}, domain.ServerSourceMX)

		return servers, nil
	case hasDomainSuffix(host, "protection.outlook.com"):
		return domain.MailServers{}, ErrMicrosoftOAuth
	}

	base, err := publicsuffix.EffectiveTLDPlusOne(host)
	if err != nil {
		return domain.MailServers{}, fmt.Errorf("base domain of %s: %w", host, err)
	}

	if servers, ok := presetServers(address{email: addr.email, domain: base}, domain.ServerSourceMX); ok {
		return servers, nil
	}

	// The database was already asked for the address's own domain.
	if base == addr.domain || !domainPattern.MatchString(base) {
		return domain.MailServers{}, fmt.Errorf("mx %s: %w", host, errNoConfig)
	}

	return f.fetchConfig(ctx, ispdbURL+base, addr, domain.ServerSourceMX)
}

func (f *Finder) fetchConfig(ctx context.Context, u string, addr address, source domain.ServerSource) (domain.MailServers, error) {
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return domain.MailServers{}, fmt.Errorf("new request: %w", err)
	}

	res, err := f.httpClient.Do(req)
	if err != nil {
		return domain.MailServers{}, fmt.Errorf("get %s: %w", u, err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return domain.MailServers{}, fmt.Errorf("get %s: status %d: %w", u, res.StatusCode, errNoConfig)
	}

	body, err := io.ReadAll(io.LimitReader(res.Body, maxConfigBytes+1))
	if err != nil {
		return domain.MailServers{}, fmt.Errorf("read %s: %w", u, err)
	}

	if len(body) > maxConfigBytes {
		return domain.MailServers{}, fmt.Errorf("read %s: larger than %d bytes: %w", u, maxConfigBytes, errNoConfig)
	}

	servers, err := parseConfig(body, addr)
	if err != nil {
		return domain.MailServers{}, fmt.Errorf("parse %s: %w", u, err)
	}

	servers.Source = source

	return servers, nil
}

// presets are the servers of the providers most people use, so their addresses need no
// lookup.
var presets = []struct {
	domains []string
	servers domain.MailServers
}{
	{
		domains: []string{"gmail.com", "googlemail.com"},
		servers: domain.MailServers{
			IMAPHost:     domain.GmailIMAPHost,
			IMAPPort:     993,
			IMAPSecurity: domain.IMAPSecurityTLS,
			SMTPHost:     domain.GmailSMTPHost,
			SMTPPort:     465,
			SMTPSecurity: domain.SMTPSecurityTLS,
			Provider:     domain.ProviderGmail,
		},
	},
	{
		domains: []string{"icloud.com", "me.com", "mac.com"},
		servers: domain.MailServers{
			IMAPHost:     domain.ICloudIMAPHost,
			IMAPPort:     993,
			IMAPSecurity: domain.IMAPSecurityTLS,
			SMTPHost:     domain.ICloudSMTPHost,
			SMTPPort:     587,
			SMTPSecurity: domain.SMTPSecuritySTARTTLS,
			Provider:     domain.ProviderICloud,
		},
	},
}

// presetServers returns the preset of addr's domain. The username is the whole address,
// which both of iCloud's servers take; its SMTP server takes nothing else.
func presetServers(addr address, source domain.ServerSource) (domain.MailServers, bool) {
	for _, p := range presets {
		for _, d := range p.domains {
			if addr.domain == d {
				servers := p.servers
				servers.Username = addr.email
				servers.Source = source

				return servers, true
			}
		}
	}

	return domain.MailServers{}, false
}

// isMicrosoftConsumerDomain reports whether d is one of Microsoft's own mail domains,
// such as outlook.com, hotmail.co.uk or live.fr.
func isMicrosoftConsumerDomain(d string) bool {
	if d == "msn.com" {
		return true
	}

	name, rest, _ := strings.Cut(d, ".")
	switch name {
	case "outlook", "hotmail", "live":
	default:
		return false
	}

	suffix, icann := publicsuffix.PublicSuffix(d)

	return icann && suffix == rest
}

// isMicrosoftHost reports whether an IMAP server is Microsoft's, which takes only Sign in
// with Microsoft.
func isMicrosoftHost(host string) bool {
	host = strings.ToLower(host)

	return hasDomainSuffix(host, "outlook.com") || hasDomainSuffix(host, "office365.com")
}

// hasDomainSuffix reports whether host is d or a name under it.
func hasDomainSuffix(host, d string) bool {
	return host == d || strings.HasSuffix(host, "."+d)
}
