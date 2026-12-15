package keyspace_test

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/innotechdevops/core/redisx/keyspace"
)

func mustNew(t *testing.T, house, env string) keyspace.KeySpace {
	t.Helper()
	ks, err := keyspace.New(house, env)
	if err != nil {
		t.Fatalf("New(%q, %q) unexpected error: %v", house, env, err)
	}
	return ks
}

func mustPanic(t *testing.T, name string, fn func()) {
	t.Helper()
	defer func() {
		if r := recover(); r == nil {
			t.Errorf("%s: expected panic, got none", name)
		}
	}()
	fn()
}

func TestNew_HouseMapping(t *testing.T) {
	rows := []struct {
		house      string
		wantPrefix string
	}{
		{"climate-tech", "climate:prod"},
		{"lotuss", "lotus:prod"},
		{"mall-analytic", "mall:prod"},
		{"altervim", "alter:prod"},
		{"egat", "egat:prod"},
		{"inno-team", "inno:prod"},
		// the token itself is accepted and gives the same result
		{"climate", "climate:prod"},
		{"lotus", "lotus:prod"},
		{"mall", "mall:prod"},
		{"alter", "alter:prod"},
		{"inno", "inno:prod"},
	}
	for _, r := range rows {
		t.Run(r.house, func(t *testing.T) {
			ks := mustNew(t, r.house, "production")
			if got := ks.Prefix(); got != r.wantPrefix {
				t.Errorf("Prefix() = %q, want %q", got, r.wantPrefix)
			}
		})
	}
}

func TestNew_StageMapping(t *testing.T) {
	rows := []struct {
		env       string
		wantStage string
	}{
		{"production", "prod"},
		{"production-climate", "prod"},
		{"production-cpaxtra", "prod"},
		{"development", "dev"},
		{"devremote", "dev"},
		{"local", "local"},
		{"staging", "stg"},
		{"demo", "demo"},
		{"nas", "nas"},
		{"compare", "cmp"},
		{"test", "test"},
	}
	for _, r := range rows {
		t.Run(r.env, func(t *testing.T) {
			ks := mustNew(t, "climate-tech", r.env)
			if got := ks.Stage(); got != r.wantStage {
				t.Errorf("Stage() = %q, want %q", got, r.wantStage)
			}
			wantPrefix := "climate:" + r.wantStage
			if got := ks.Prefix(); got != wantPrefix {
				t.Errorf("Prefix() = %q, want %q", got, wantPrefix)
			}
			stage, ok := keyspace.StageOf(r.env)
			if !ok || stage != r.wantStage {
				t.Errorf("StageOf(%q) = (%q, %v), want (%q, true)", r.env, stage, ok, r.wantStage)
			}
		})
	}
}

func TestNew_BadEnv(t *testing.T) {
	envs := []string{"", "unknown", "prod", "Production", " production", "production ", "PRODUCTION"}
	for _, env := range envs {
		t.Run("env="+env, func(t *testing.T) {
			_, err := keyspace.New("climate-tech", env)
			if err == nil {
				t.Fatalf("New(climate-tech, %q) = nil error, want error", env)
			}
			if env != "" && !strings.Contains(err.Error(), env) {
				t.Errorf("error %q does not contain the env value %q", err.Error(), env)
			}
			stage, ok := keyspace.StageOf(env)
			if ok {
				t.Errorf("StageOf(%q) = (%q, true), want ok=false", env, stage)
			}
		})
	}
}

func TestNew_BadHouse(t *testing.T) {
	houses := []string{"", "unknown-house", "Climate-Tech", "CLIMATE", "Lotuss", "EGAT"}
	for _, house := range houses {
		t.Run("house="+house, func(t *testing.T) {
			_, err := keyspace.New(house, "production")
			if err == nil {
				t.Fatalf("New(%q, production) = nil error, want error", house)
			}
			if house != "" && !strings.Contains(err.Error(), house) {
				t.Errorf("error %q does not contain the house value %q", err.Error(), house)
			}
		})
	}
}

func TestProductionVariantsAreIdentical(t *testing.T) {
	a := mustNew(t, "climate-tech", "production")
	b := mustNew(t, "climate-tech", "production-cpaxtra")
	c := mustNew(t, "climate-tech", "production-climate")
	for name, ks := range map[string]keyspace.KeySpace{"production": a, "production-cpaxtra": b, "production-climate": c} {
		if got := ks.Prefix(); got != "climate:prod" {
			t.Errorf("%s Prefix() = %q, want climate:prod", name, got)
		}
	}
	if a.Key("ingress", "alarmactive", "s1", "src") != b.Key("ingress", "alarmactive", "s1", "src") {
		t.Errorf("Key differs between production and production-cpaxtra")
	}
	if a.Key("ingress", "feedregistry") != c.Key("ingress", "feedregistry") {
		t.Errorf("Key differs between production and production-climate")
	}
	if a.TaggedKey("ingress", "anomaly", "t:1:2") != b.TaggedKey("ingress", "anomaly", "t:1:2") {
		t.Errorf("TaggedKey differs between production and production-cpaxtra")
	}
}

func TestDevAndProdDiffer(t *testing.T) {
	dev := mustNew(t, "climate-tech", "development")
	prod := mustNew(t, "climate-tech", "production")
	if dev.Prefix() == prod.Prefix() {
		t.Errorf("dev and prod Prefix are equal: %q", dev.Prefix())
	}
	if dev.Key("ingress", "x", "a") == prod.Key("ingress", "x", "a") {
		t.Errorf("dev and prod Key are equal")
	}
}

func TestKey_Golden(t *testing.T) {
	prod := mustNew(t, "climate-tech", "production")
	dev := mustNew(t, "climate-tech", "development")

	rows := []struct {
		name string
		got  string
		want string
	}{
		{"alarmactive", prod.Key("ingress", "alarmactive", "store1", "dixell"), "climate:prod:ingress:alarmactive:store1:dixell"},
		{"sso state", dev.Key("sso", "state", "abc123"), "climate:dev:sso:state:abc123"},
		{"no rest", prod.Key("ingress", "feedregistry"), "climate:prod:ingress:feedregistry"},
		{"one rest", prod.Key("ingress", "lastpayload", "s1"), "climate:prod:ingress:lastpayload:s1"},
	}
	for _, r := range rows {
		if r.got != r.want {
			t.Errorf("%s: got %q, want %q", r.name, r.got, r.want)
		}
	}
}

func TestKey_RestSanitised(t *testing.T) {
	prod := mustNew(t, "climate-tech", "production")
	rows := []struct {
		name string
		rest []string
		want string
	}{
		{"open brace", []string{"a{b"}, "climate:prod:ingress:k:a_b"},
		{"close brace", []string{"a}b"}, "climate:prod:ingress:k:a_b"},
		{"both braces", []string{"{x}"}, "climate:prod:ingress:k:_x_"},
		{"second element", []string{"ok", "b{c}d"}, "climate:prod:ingress:k:ok:b_c_d"},
		{"other chars kept", []string{"a-b.c_d", "E 1"}, "climate:prod:ingress:k:a-b.c_d:E 1"},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			var got string
			func() {
				defer func() {
					if rec := recover(); rec != nil {
						t.Errorf("Key panicked on external rest %q: %v", r.rest, rec)
					}
				}()
				got = prod.Key("ingress", "k", r.rest...)
			}()
			if got != r.want {
				t.Errorf("got %q, want %q", got, r.want)
			}
		})
	}
}

func TestTaggedKey_Golden(t *testing.T) {
	prod := mustNew(t, "climate-tech", "production")
	got := prod.TaggedKey("ingress", "anomaly", "spike:5:1700000000")
	want := "climate:prod:ingress:anomaly:{spike:5:1700000000}"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if n := strings.Count(got, "{"); n != 1 {
		t.Errorf("count of { = %d, want 1", n)
	}
	if n := strings.Count(got, "}"); n != 1 {
		t.Errorf("count of } = %d, want 1", n)
	}
	if !strings.HasSuffix(got, "}") {
		t.Errorf("key %q does not end with }", got)
	}
}

func TestPanics_BadSegments(t *testing.T) {
	ks := mustNew(t, "climate-tech", "production")

	mustPanic(t, "Key empty ns", func() { ks.Key("", "kind", "a") })
	mustPanic(t, "Key ns with {", func() { ks.Key("n{s", "kind") })
	mustPanic(t, "Key ns with }", func() { ks.Key("n}s", "kind") })
	mustPanic(t, "Key ns with colon", func() { ks.Key("n:s", "kind") })

	mustPanic(t, "TaggedKey empty ns", func() { ks.TaggedKey("", "kind", "t") })
	mustPanic(t, "TaggedKey empty kind", func() { ks.TaggedKey("ns", "", "t") })
	mustPanic(t, "TaggedKey empty tag", func() { ks.TaggedKey("ns", "kind", "") })
	mustPanic(t, "TaggedKey ns with {", func() { ks.TaggedKey("n{s", "kind", "t") })
	mustPanic(t, "TaggedKey kind with }", func() { ks.TaggedKey("ns", "ki}nd", "t") })
	mustPanic(t, "TaggedKey tag with {", func() { ks.TaggedKey("ns", "kind", "t{x") })
	mustPanic(t, "TaggedKey tag with }", func() { ks.TaggedKey("ns", "kind", "t}x") })
	mustPanic(t, "TaggedKey ns with colon", func() { ks.TaggedKey("n:s", "kind", "t") })
	mustPanic(t, "TaggedKey kind with {", func() { ks.TaggedKey("ns", "ki{nd", "t") })
}

func TestKey_KindIsExternalData(t *testing.T) {
	prod := mustNew(t, "climate-tech", "production")
	rows := []struct {
		name string
		got  string
		want string
	}{
		{"store id", prod.Key("store", "1234"), "climate:prod:store:1234"},
		{"braces in kind", prod.Key("store", "a{b}"), "climate:prod:store:a_b_"},
		{"kind then rest", prod.Key("ingress", "dq", "rules"), "climate:prod:ingress:dq:rules"},
		{"colon in kind", prod.Key("ingress", "dq:rules"), "climate:prod:ingress:dq:rules"},
		{"tagged colon in kind", prod.TaggedKey("ingress", "anomaly:meta", "sensor:5:100"), "climate:prod:ingress:anomaly:meta:{sensor:5:100}"},
	}
	for _, r := range rows {
		if r.got != r.want {
			t.Errorf("%s: got %q, want %q", r.name, r.got, r.want)
		}
	}
	// empty kind and empty rest element must not panic
	for name, fn := range map[string]func(){
		"empty kind":         func() { prod.Key("ns", "") },
		"empty rest element": func() { prod.Key("ns", "kind", "") },
	} {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s: unexpected panic: %v", name, r)
				}
			}()
			fn()
		}()
	}
}

func TestZeroValuePanics(t *testing.T) {
	var ks keyspace.KeySpace
	mustPanic(t, "zero Key", func() { ks.Key("ingress", "alarmactive", "a") })
	mustPanic(t, "zero TaggedKey", func() { ks.TaggedKey("ingress", "anomaly", "t") })
}

// goListDeps returns the dependency import paths of pkg via `go list -deps`.
func goListDeps(t *testing.T, pkg string) []string {
	t.Helper()
	out, err := exec.Command("go", "list", "-deps", pkg).CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps %s failed: %v\n%s", pkg, err, out)
	}
	return strings.Fields(string(out))
}

func hasGoRedis(deps []string) bool {
	for _, d := range deps {
		if strings.HasPrefix(d, "github.com/redis/go-redis") || strings.HasPrefix(d, "github.com/go-redis/") {
			return true
		}
	}
	return false
}

func TestPackageDoesNotDependOnGoRedis(t *testing.T) {
	// control: the parent redisx package does import go-redis, so the query can see it
	if !hasGoRedis(goListDeps(t, "github.com/innotechdevops/core/redisx")) {
		t.Fatalf("control failed: redisx deps do not show go-redis, query is not trustworthy")
	}
	deps := goListDeps(t, "github.com/innotechdevops/core/redisx/keyspace")
	if len(deps) == 0 {
		t.Fatalf("go list returned no deps for keyspace")
	}
	if hasGoRedis(deps) {
		t.Errorf("keyspace must not depend on go-redis; deps: %v", deps)
	}
}
