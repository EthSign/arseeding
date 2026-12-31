package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v2"
)

func TestWalletFlags(t *testing.T) {
	t.Setenv("KEY_PATH", "env.json")
	t.Setenv("KEY_JSON", `{"source":"env"}`)
	for _, tc := range []struct {
		name string
		args []string
		path string
		json string
	}{
		{"environment", nil, "env.json", `{"source":"env"}`},
		{"flags override environment", []string{"--key_path", "flag.json", "--key_json", `{"source":"flag"}`}, "flag.json", `{"source":"flag"}`},
		{"clear JSON to use file", []string{"--key_json="}, "env.json", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := newApp()
			var path, keyJSON string
			app.Action = func(c *cli.Context) error {
				path, keyJSON = c.String("key_path"), c.String("key_json")
				return nil
			}
			require.NoError(t, app.Run(append([]string{"arseeding"}, tc.args...)))
			require.Equal(t, tc.path, path)
			require.Equal(t, tc.json, keyJSON)
		})
	}
}

func TestHelpDoesNotPrintWalletJSON(t *testing.T) {
	t.Setenv("KEY_JSON", `{"d":"private-test-value"}`)
	t.Setenv("NO_FEE_API_KEY", "private-upload-key")
	app := newApp()
	var output bytes.Buffer
	app.Writer = &output
	require.NoError(t, app.Run([]string{"arseeding", "--help"}))
	require.True(t, strings.Contains(output.String(), "--key_json"))
	require.False(t, strings.Contains(output.String(), "private-test-value"))
	require.NotContains(t, output.String(), "private-upload-key")
}

func TestS3CredentialsHaveNoBuiltInDefaults(t *testing.T) {
	for _, flag := range newApp().Flags {
		switch flag.Names()[0] {
		case "s3_acc_key", "s3_secret_key":
			require.True(t, flag.(*cli.StringFlag).Value == "", "unexpected default for %s", flag.Names()[0])
		}
	}
}

func TestUploadKeyFlags(t *testing.T) {
	t.Setenv("NO_FEE_API_KEY", "env-key")
	t.Setenv("NO_FEE", "true")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "env-key"},
		{[]string{"--no_fee_api_key", "flag-key"}, "flag-key"},
	} {
		app := newApp()
		app.Action = func(c *cli.Context) error {
			require.Equal(t, tc.want, c.String("no_fee_api_key"))
			return nil
		}
		require.NoError(t, app.Run(append([]string{"arseeding"}, tc.args...)))
	}
}
