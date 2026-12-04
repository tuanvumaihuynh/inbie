package sqlite_test

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io/fs"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/sqlc"
)

const (
	benchMessages = 500_000
	benchRuns     = 50
	benchP95Limit = 20 * time.Millisecond
	// benchVersion changes the cached database's name when the generator changes.
	benchVersion = 3
)

type benchQuery struct {
	name   string
	filter domain.SearchFilter
}

func benchQueries() []benchQuery {
	sent, drafts, trash := domain.MailboxRoleSent, domain.MailboxRoleDrafts, domain.MailboxRoleTrash

	return []benchQuery{
		{name: "rare word", filter: domain.SearchFilter{Words: []string{"zyzzyva"}}},
		{name: "common word", filter: domain.SearchFilter{Words: []string{"invoice"}}},
		{name: "two-letter prefix", filter: domain.SearchFilter{Words: []string{"in"}}},
		{name: "two common words", filter: domain.SearchFilter{Words: []string{"invoice", "project"}}},
		{name: "from: frequent sender", filter: domain.SearchFilter{From: []string{"lena@nordicstudio.co"}}},
		{name: "from: rare sender", filter: domain.SearchFilter{From: []string{benchRareSender}}},
		{name: "word and negation", filter: domain.SearchFilter{Words: []string{"invoice"}, NotWords: []string{"project"}}},
		{name: "negation alone", filter: domain.SearchFilter{NotWords: []string{"newsletter"}}},
		{name: "word in sent", filter: domain.SearchFilter{Words: []string{"invoice"}, Role: &sent}},
		{name: "sent", filter: domain.SearchFilter{Role: &sent}},
		{name: "empty drafts", filter: domain.SearchFilter{Role: &drafts}},
		{name: "word in empty drafts", filter: domain.SearchFilter{Words: []string{"invoice"}, Role: &drafts}},
		{name: "trash", filter: domain.SearchFilter{Role: &trash}},
		{name: "word in trash", filter: domain.SearchFilter{Words: []string{"invoice"}, Role: &trash}},
		{name: "unread in trash", filter: domain.SearchFilter{Role: &trash, Seen: new(false)}},
	}
}

// TestSearchBenchmark times the search queries on a generated mailbox of 500,000
// messages and fails when a query's nearest-rank p95 is over 20 ms. It runs only when
// INBIE_SEARCH_BENCH_DIR names a directory, where the database is kept between runs.
func TestSearchBenchmark(t *testing.T) {
	dir := os.Getenv("INBIE_SEARCH_BENCH_DIR")
	if dir == "" {
		t.Skip("set INBIE_SEARCH_BENCH_DIR to run the search benchmark")
	}

	ctx := context.Background()
	path := filepath.Join(dir, benchDBName(t))

	if _, err := os.Stat(path); err != nil {
		require.ErrorIs(t, err, fs.ErrNotExist)
		require.NoError(t, os.MkdirAll(dir, 0o750))
		buildBenchDB(t, path)
	}

	db, err := sqlite.Open(ctx, path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	search := sqlite.NewSearchStore(db)

	var report strings.Builder
	fmt.Fprintf(&report, "\n%-22s %8s %8s %8s %8s\n", "query", "results", "p50", "p95", "max")

	var slow []string
	for _, q := range benchQueries() {
		q.filter.Limit = 50

		ids, err := search.SearchMessages(ctx, q.filter)
		require.NoError(t, err, q.name)

		durations := make([]time.Duration, benchRuns)
		for i := range durations {
			start := time.Now()
			_, err := search.SearchMessages(ctx, q.filter)
			durations[i] = time.Since(start)
			require.NoError(t, err, q.name)
		}

		slices.Sort(durations)
		p95 := nearestRank(durations, 95)
		fmt.Fprintf(&report, "%-22s %8d %8s %8s %8s\n", q.name, len(ids),
			ms(nearestRank(durations, 50)), ms(p95), ms(durations[len(durations)-1]))

		if p95 > benchP95Limit {
			slow = append(slow, q.name)
		}
	}

	t.Log(report.String())
	require.Empty(t, slow, "queries with a p95 over %s", benchP95Limit)
}

// nearestRank returns the p-th percentile of sorted: the sample at rank ceil(p/100*n),
// counting from 1.
func nearestRank(sorted []time.Duration, p int) time.Duration {
	return sorted[(p*len(sorted)+99)/100-1]
}

func ms(d time.Duration) string {
	return fmt.Sprintf("%.2fms", float64(d.Microseconds())/1000)
}

// benchDBName names the cached database after the generator and the migrations, so a
// change to either builds a new one.
func benchDBName(t *testing.T) string {
	t.Helper()

	files, err := filepath.Glob("migration/*.sql")
	require.NoError(t, err)

	h := sha256.New()
	for _, file := range files {
		data, err := os.ReadFile(file)
		require.NoError(t, err)
		h.Write(data)
	}

	return fmt.Sprintf("search-bench-v%d-%d-%s.db", benchVersion, benchMessages, hex.EncodeToString(h.Sum(nil))[:12])
}

const benchRareSender = "rowan.okafor@quietharbor.dev"

var (
	benchFirstNames = strings.Fields("Lena Vux Alice Bao Carlos Dana Elif Farah Gus Hana Ivan Jonas Kenji Lior Maya Nils Omar Priya Quinn Rosa Sami Tara Uma Viktor Wen Xavier Yara Zoe Rowan Mai")
	benchLastNames  = strings.Fields("Hoffmann Nguyen Smith Tran Garcia Kim Okafor Rossi Larsen Novak Sato Cohen Ali Patel Silva Moreau Jansen Kowalski Haddad Berg")
	benchEnglish    = strings.Fields(`the to and of a in for is on that you this with be it are as at your we have will from or
		can by not our if but all please let me know thanks hi hello regards best team meeting call week today tomorrow
		update review attached file report payment account order shipping delivery customer support request issue
		question answer schedule time date plan budget design release version build server client deploy launch
		contract agreement signed draft final notes summary details information access password security login
		subscription renewal receipt total amount due paid price quote discount offer trial license key product
		feature bug fix test data user email message reply forward note follow up thank looking forward cheers`)
	benchSyllables = strings.Fields("ba be bi bo bu da de di do du ka ke ki ko ku la le li lo lu ma me mi mo mu na ne ni no nu ra re ri ro ru sa se si so su ta te ti to tu in an en on un")
)

type benchContact struct {
	name, email string
}

type benchThread struct {
	id      uuid.UUID
	subject string
	body    string
}

// benchCorpus makes the same mailbox on every run: names, sizes, threads, and quoted
// replies drawn from fixed seeds.
type benchCorpus struct {
	r        *rand.Rand
	vocab    []string
	word     *rand.Zipf
	contacts []benchContact
	sender   *rand.Zipf
	threads  []benchThread
}

func newBenchCorpus() *benchCorpus {
	r := rand.New(rand.NewPCG(1, 2))

	vocab := slices.Clone(benchEnglish)
	for len(vocab) < 40_000 {
		var b strings.Builder
		for range 2 + r.IntN(3) {
			b.WriteString(benchSyllables[r.IntN(len(benchSyllables))])
		}
		vocab = append(vocab, b.String())
	}

	contacts := []benchContact{{name: "Lena Hoffmann", email: "lena@nordicstudio.co"}}
	for i := 1; len(contacts) < 5000; i++ {
		first := benchFirstNames[r.IntN(len(benchFirstNames))]
		last := benchLastNames[r.IntN(len(benchLastNames))]
		domainName := vocab[len(benchEnglish)+r.IntN(800)] + []string{".com", ".io", ".dev", ".co", ".org"}[r.IntN(5)]
		contacts = append(contacts, benchContact{
			name:  first + " " + last,
			email: fmt.Sprintf("%s.%s%d@%s", strings.ToLower(first), strings.ToLower(last), i, domainName),
		})
	}
	contacts[4000] = benchContact{name: "Rowan Okafor", email: benchRareSender}

	return &benchCorpus{
		r:        r,
		vocab:    vocab,
		word:     rand.NewZipf(r, 1.1, 4, uint64(len(vocab)-1)),
		contacts: contacts,
		sender:   rand.NewZipf(r, 1.2, 2, uint64(len(contacts)-1)),
	}
}

func (c *benchCorpus) text(size int) string {
	var b strings.Builder
	for b.Len() < size {
		b.WriteString(c.vocab[c.word.Uint64()])
		if c.r.IntN(12) == 0 {
			b.WriteString(".\n")
		} else {
			b.WriteByte(' ')
		}
	}

	return b.String()
}

// bodySize draws a size from a log-normal spread around 1 KB, from a few words up to
// about 50 KB.
func (c *benchCorpus) bodySize() int {
	return min(50_000, max(40, int(1000*math.Exp(c.r.NormFloat64()*0.9))))
}

type benchMessage struct {
	threadID      uuid.UUID
	subject       string
	from          benchContact
	to            []benchContact
	role          domain.MailboxRole
	seen, flagged bool
	text, quoted  string
	attachments   []string
	newThread     bool
}

func (c *benchCorpus) next(i int, me benchContact) benchMessage {
	r := c.r
	var m benchMessage

	sent := r.IntN(100) < 15
	contact := c.contacts[c.sender.Uint64()]
	if sent {
		m.from, m.to = me, []benchContact{contact}
	} else {
		m.from, m.to = contact, []benchContact{me}
	}

	if r.IntN(5) == 0 {
		m.to = append(m.to, c.contacts[c.sender.Uint64()])
	}

	m.text = c.text(c.bodySize())
	if r.IntN(4) == 0 {
		m.text += " invoice"
	}

	if r.IntN(4) == 0 {
		m.text += " project"
	}

	if i%100_000 == 7 {
		m.text += " zyzzyva"
	}

	if len(c.threads) > 0 && r.IntN(100) < 40 {
		th := &c.threads[len(c.threads)-1-r.IntN(min(200, len(c.threads)))]
		m.threadID = th.id
		m.subject = "Re: " + th.subject
		m.quoted = th.body[:min(len(th.body), 4000)]
		th.body = m.text
	} else {
		m.threadID = uuid.NewV7()
		m.subject = strings.TrimSpace(c.text(20 + r.IntN(40)))
		if r.IntN(10) == 0 {
			m.subject = "Weekly newsletter: " + m.subject
		}

		c.threads = append(c.threads, benchThread{id: m.threadID, subject: m.subject, body: m.text})
		m.newThread = true
	}

	switch n := r.IntN(100); {
	case sent:
		m.role = domain.MailboxRoleSent
	case n < 10:
		m.role = domain.MailboxRoleInbox
	case n < 11:
		m.role = domain.MailboxRoleTrash
	default:
		m.role = domain.MailboxRoleArchive
	}

	m.seen = r.IntN(10) != 0
	m.flagged = r.IntN(50) == 0

	if r.IntN(100) < 15 {
		for range 1 + r.IntN(3) {
			ext := []string{"pdf", "png", "jpg", "docx", "xlsx", "zip"}[r.IntN(6)]
			m.attachments = append(m.attachments, c.vocab[c.word.Uint64()]+"-"+c.vocab[c.word.Uint64()]+"."+ext)
		}
	}

	return m
}

func buildBenchDB(t *testing.T, path string) {
	t.Helper()

	ctx := context.Background()
	start := time.Now()
	tmp := path + ".tmp"
	require.NoError(t, removeDB(tmp))

	db, err := sqlite.Open(ctx, tmp)
	require.NoError(t, err)
	require.NoError(t, sqlite.Migrate(ctx, db))

	account := testAccount("me@stint.dev")
	require.NoError(t, sqlite.NewAccountStore(db, sqlc.Queries{}).CreateAccount(ctx, account))

	mailboxes := map[domain.MailboxRole]uuid.UUID{}
	for path, role := range map[string]domain.MailboxRole{
		"INBOX":   domain.MailboxRoleInbox,
		"Sent":    domain.MailboxRoleSent,
		"Archive": domain.MailboxRoleArchive,
		"Trash":   domain.MailboxRoleTrash,
		"Drafts":  domain.MailboxRoleDrafts,
	} {
		mailbox := domain.Mailbox{ID: uuid.NewV7(), AccountID: account.ID, Path: path, Role: &role}
		require.NoError(t, sqlite.NewMailboxStore(db, sqlc.Queries{}).CreateMailbox(ctx, mailbox))
		mailboxes[role] = mailbox.ID
	}

	me := benchContact{name: "Vux", email: "me@stint.dev"}
	corpus := newBenchCorpus()
	received := time.Date(2016, 1, 1, 0, 0, 0, 0, time.UTC)
	step := time.Duration(int64(10*365*24*time.Hour) / benchMessages)

	const batch = 2000
	for lo := 0; lo < benchMessages; lo += batch {
		err := db.WithTx(ctx, func(tx *sql.Tx) error {
			for i := lo; i < min(lo+batch, benchMessages); i++ {
				received = received.Add(time.Duration(corpus.r.Int64N(int64(2 * step)))).Truncate(time.Second)
				m := corpus.next(i, me)
				ids, ok := domain.MessageIDsAt(received)
				if !ok {
					return fmt.Errorf("no message id holds %s", received)
				}

				id := ids.First + domain.MessageID(i%domain.MessageIDsPerSecond)
				if err := insertBenchMessage(ctx, tx, account.ID, id, received, m); err != nil {
					return err
				}

				_, err := tx.ExecContext(ctx, `INSERT INTO locations (account_id, mailbox_id, uid, message_rowid) VALUES (?, ?, ?, ?)`,
					account.ID.String(), mailboxes[m.role].String(), i+1, int64(id))
				if err != nil {
					return fmt.Errorf("insert location: %w", err)
				}
			}

			return nil
		})
		require.NoError(t, err)
	}

	_, err = sqlite.Writer(db).ExecContext(ctx, `INSERT INTO messages_fts (messages_fts) VALUES ('optimize')`)
	require.NoError(t, err)
	_, err = sqlite.Writer(db).ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
	require.NoError(t, err)
	require.NoError(t, db.Close())
	require.NoError(t, os.Rename(tmp, path))

	t.Logf("built %d messages in %s", benchMessages, time.Since(start).Round(time.Second))
}

func removeDB(path string) error {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.Remove(path + suffix); err != nil && !os.IsNotExist(err) {
			return err
		}
	}

	return nil
}

func insertBenchMessage(ctx context.Context, tx *sql.Tx, accountID uuid.UUID, id domain.MessageID, received time.Time, m benchMessage) error {
	if m.newThread {
		if _, err := tx.ExecContext(ctx, `INSERT INTO threads (id, account_id) VALUES (?, ?)`, m.threadID.String(), accountID.String()); err != nil {
			return fmt.Errorf("insert thread: %w", err)
		}
	}

	message := domain.Message{Subject: m.subject}
	message.Addresses = append(message.Addresses, domain.Address{Kind: domain.AddressKindFrom, Email: m.from.email, Name: m.from.name})
	for _, to := range m.to {
		message.Addresses = append(message.Addresses, domain.Address{Kind: domain.AddressKindTo, Email: to.email, Name: to.name})
	}

	_, err := tx.ExecContext(ctx, `INSERT INTO messages (rowid, account_id, thread_id, reference_ids, subject, from_text, to_text,
		received_at, size, seen, flagged, has_attachments) VALUES (?, ?, ?, '', ?, ?, ?, ?, ?, ?, ?, ?)`,
		int64(id), accountID.String(), m.threadID.String(), m.subject, message.FromText(), message.ToText(),
		received.UnixMilli(), len(m.text)+len(m.quoted)+500, m.seen, m.flagged, len(m.attachments) > 0)
	if err != nil {
		return fmt.Errorf("insert message: %w", err)
	}

	positions := map[domain.AddressKind]int{}
	for _, a := range message.Addresses {
		_, err := tx.ExecContext(ctx, `INSERT INTO message_addresses (message_rowid, kind, position, email, name) VALUES (?, ?, ?, ?, ?)`,
			int64(id), string(a.Kind), positions[a.Kind], a.Email, a.Name)
		if err != nil {
			return fmt.Errorf("insert address: %w", err)
		}

		positions[a.Kind]++
	}

	_, err = tx.ExecContext(ctx, `INSERT INTO message_bodies (message_rowid, text, quoted, attachments) VALUES (?, ?, ?, ?)`,
		int64(id), m.text, m.quoted, strings.Join(m.attachments, "\n"))
	if err != nil {
		return fmt.Errorf("insert body: %w", err)
	}

	return nil
}

func TestNearestRank(t *testing.T) {
	samples := func(n int) []time.Duration {
		s := make([]time.Duration, n)
		for i := range s {
			s[i] = time.Duration(i + 1)
		}

		return s
	}

	require.Equal(t, time.Duration(48), nearestRank(samples(50), 95))
	require.Equal(t, time.Duration(95), nearestRank(samples(100), 95))
	require.Equal(t, time.Duration(1), nearestRank(samples(1), 95))
	require.Equal(t, time.Duration(10), nearestRank(samples(20), 50))
}
