package applier

import (
	"encoding/json"
	"io"
	"os"
	"sync"

	log "github.com/sirupsen/logrus"
	"github.com/skeema/skeema/internal/tengo"
)

type JSONDiff struct {
	Diff       *tengo.SchemaDiff `json:"diff,omitempty"`
	Statements []string          `json:"statements,omitempty"`
}

type jsonDiffPrinter struct {
	diff  *tengo.SchemaDiff
	diffs []string
	m     sync.Mutex
	w     io.Writer
}

func (jp *jsonDiffPrinter) Print(stmt PlannedStatement) {
	jp.m.Lock()
	defer jp.m.Unlock()
	jp.diffs = append(jp.diffs, stmt.Statement())
}

func (jp *jsonDiffPrinter) SetDiff(diff *tengo.SchemaDiff) {
	jp.m.Lock()
	defer jp.m.Unlock()
	jp.diff = diff
}

func (jp *jsonDiffPrinter) SetWriter(w io.Writer) {
	jp.m.Lock()
	defer jp.m.Unlock()
	jp.w = w
}

func (jp *jsonDiffPrinter) Finish(_ *Target) {
	jp.m.Lock()
	defer func() {
		// Reset the state of the jsonDiffPrinter
		jp.diffs = nil
		jp.m.Unlock()
	}()

	// If no writer is set, default to os.Stdout
	if jp.w == nil {
		jp.w = os.Stdout
	}

	e := json.NewEncoder(jp.w)
	e.SetIndent("", "  ")
	err := e.Encode(
		&JSONDiff{
			jp.diff,
			jp.diffs,
		},
	)
	if err != nil {
		log.Fatalf("json diff encoding failed: %v", err)
	}
}
