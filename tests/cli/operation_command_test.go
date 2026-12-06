package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/gosaz-dev/gosaz/audit"
	"github.com/gosaz-dev/gosaz/cli/core"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/operation"
)

// covers: F-cli-015
func TestOperationCommandRunsWithDefaultSystemCLIActor(t *testing.T) {
	database, err := db.NewDBWithDriver("sqlite3", filepath.Join(t.TempDir(), "op.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if err := audit.NewSQLSink(database).EnsureSchema(context.Background()); err != nil {
		t.Fatal(err)
	}
	runner := operation.NewRunner(database, audit.NewSQLSink(database))

	type inT struct {
		Value string `json:"value"`
	}
	type outT struct {
		Value string `json:"value"`
		Actor string `json:"actor"`
	}
	op := operation.Operation[inT, outT]{
		Name:       "demo.echo",
		Permission: "demo.echo",
		Run: func(_ context.Context, _ operation.Transaction, actor operation.Actor, in inT) (outT, []operation.Effect, error) {
			return outT{Value: in.Value, Actor: actor.ID()}, nil, nil
		},
	}

	cli := core.NewContext() // default actor is System("cli") per docs
	// give the default system actor the permission
	cli.Principal.PermissionNames = []string{"demo.echo"}

	var out bytes.Buffer
	cmd := core.OperationCommand[inT, outT]{
		Runner:    runner,
		Operation: op,
		Input:     bytes.NewBufferString(`{"value":"hello"}`),
		Output:    &out,
	}
	if err := cmd.Execute(context.Background(), cli); err != nil {
		t.Fatalf("execute: %v", err)
	}

	var got outT
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("decode output %q: %v", out.String(), err)
	}
	if got.Value != "hello" {
		t.Fatalf("expected value hello, got %+v", got)
	}
	if got.Actor != "cli" {
		t.Fatalf("expected default actor System(\"cli\") id=cli, got %q", got.Actor)
	}
}
