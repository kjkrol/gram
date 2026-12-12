package bench_test

import "github.com/kjkrol/gram/plugins/world/outline"

func outlineKind(r *outline.Register, name string) outline.Kind { return r.Named(name) }
