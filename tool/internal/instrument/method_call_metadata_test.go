// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package instrument

import (
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"go.opentelemetry.io/otelc/tool/internal/imports"
)

// Method matching shares a type check with function signatures and append_args.
// Verify the metadata that each consumer needs from the same source file.
func TestMethodCallMetadata(t *testing.T) {
	const src = `package p
type client struct{}
func (client) send(int) {}
func pair() (int, string) { return 1, "x" }
func consume[T any](v T, s string) {}
func run(c client) {
	c.send(42)
	cb := func(v int) int { return v }
	_ = cb(1)
	consume(pair())
}
`
	path := filepath.Join(t.TempDir(), "p.go")
	require.NoError(t, os.WriteFile(path, []byte(src), 0o600))
	info, err := checkPackageForMethodCalls("p", []string{path}, imports.ImportConfig{})
	require.NoError(t, err)
	require.NoError(t, info.firstTypeError)

	pos := func(t *testing.T, marker string) methodCallPosition {
		t.Helper()
		i := strings.Index(src, marker)
		require.NotEqual(t, -1, i)
		return methodCallPosition{
			file: filepath.Base(path),
			line: 1 + strings.Count(src[:i], "\n"),
			col:  i - strings.LastIndexByte(src[:i], '\n'),
		}
	}
	t.Run("method", func(t *testing.T) {
		sel := info.selByPos[pos(t, "send(42)")]
		require.NotNil(t, sel)
		require.Equal(t, types.MethodVal, sel.Kind())
		require.Equal(t, "send", sel.Obj().Name())
	})
	t.Run("declaration", func(t *testing.T) {
		sig := info.sigByPos[pos(t, "func run")]
		require.NotNil(t, sig)
		require.Equal(t, 1, sig.Params().Len())
		require.Equal(t, "c", sig.Params().At(0).Name())
	})
	t.Run("literal", func(t *testing.T) {
		sig := info.sigByPos[pos(t, "func(v")]
		require.NotNil(t, sig)
		require.Equal(t, 1, sig.Results().Len())
		require.Equal(t, types.Typ[types.Int], sig.Results().At(0).Type())
	})
	t.Run("tuple", func(t *testing.T) {
		arg := info.soleCallArgs[pos(t, "(pair())")]
		require.NotNil(t, arg.results)
		require.Equal(t, 2, arg.results.Len())
		require.Equal(t, types.Typ[types.String], arg.results.At(1).Type())
	})
	t.Run("inferred_callee", func(t *testing.T) {
		arg := info.soleCallArgs[pos(t, "(pair())")]
		require.NotNil(t, arg.callee)
		require.Equal(t, 2, arg.callee.Params().Len())
		require.Equal(t, types.Typ[types.Int], arg.callee.Params().At(0).Type())
	})
}

func BenchmarkMethodCallMetadata(b *testing.B) {
	const sites = 512
	src := "package p\ntype client struct{}\nfunc (client) send(int) {}\nfunc run(c client) {\n" +
		strings.Repeat("c.send(42)\n", sites) + "}\n"
	path := filepath.Join(b.TempDir(), "p.go")
	require.NoError(b, os.WriteFile(path, []byte(src), 0o600))
	b.ReportAllocs()
	for b.Loop() {
		info, err := checkPackageForMethodCalls("p", []string{path}, imports.ImportConfig{})
		if err != nil {
			b.Fatal(err)
		}
		if info.firstTypeError != nil {
			b.Fatal(info.firstTypeError)
		}
		if len(info.selByPos) != sites {
			b.Fatalf("got %d selections, want %d", len(info.selByPos), sites)
		}
	}
}
