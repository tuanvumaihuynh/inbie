package config_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/config"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

func routedConfig() config.Config {
	return config.Config{Spaces: map[string]config.Space{
		"work":     {ID: "work", Aliases: []string{"Hello@App1.com", "*@App2.com"}},
		"personal": {ID: "personal", Aliases: []string{"me@app2.com"}},
		"side":     {ID: "side", Aliases: []string{"*@side.dev", "hello@app3.com"}},
	}}
}

func TestSpaceOf(t *testing.T) {
	cfg := routedConfig()

	tests := []struct {
		address string
		want    string
	}{
		{address: "hello@app1.com", want: "work"},
		{address: " HELLO@app1.com ", want: "work"},
		{address: "x@app2.com", want: "work"},
		{address: "X@APP2.COM", want: "work"},
		{address: "me@app2.com", want: "personal"},
		{address: "Me@App2.com", want: "personal"},
		{address: "hello@app3.com", want: "side"},
		{address: "a@side.dev", want: "side"},
		{address: "x@sub.app2.com"},
		{address: "other@app1.com"},
		{address: "app2.com"},
		{address: ""},
	}

	for _, tt := range tests {
		got, ok := cfg.SpaceOf(tt.address)
		assert.Equal(t, tt.want, got, tt.address)
		assert.Equal(t, tt.want != "", ok, tt.address)
	}
}

func TestSpaceFilter(t *testing.T) {
	cfg := routedConfig()

	work, ok := cfg.SpaceFilter("work")
	require.True(t, ok)
	assert.Equal(t, domain.DeliveredToFilter{
		Addresses: []string{"hello@app1.com"},
		Domains:   []string{"app2.com"},
		Except:    []string{"me@app2.com"},
	}, work, "another Space's exact address under the domain stays out")

	personal, ok := cfg.SpaceFilter("personal")
	require.True(t, ok)
	assert.Equal(t, domain.DeliveredToFilter{Addresses: []string{"me@app2.com"}}, personal)

	_, ok = cfg.SpaceFilter("missing")
	assert.False(t, ok)
}
