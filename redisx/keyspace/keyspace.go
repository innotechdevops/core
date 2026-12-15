// Package keyspace builds Redis keys that are scoped by house and stage, so
// one shared Redis can serve several houses and environments without their
// keys colliding.
//
// Key shape:
//
//	<house>:<stage>:<ns>:<kind>[:<rest>...]
//	climate:prod:ingress:alarmactive:<store>:<source>
//	climate:dev:sso:state:<id>
//
// TaggedKey puts a single Redis Cluster hash tag at the very end:
//
//	climate:prod:ingress:anomaly:{<type>:<min>:<start>}
//	climate:prod:ingress:anomaly:meta:{<tag>}   (kind "anomaly:meta")
//
// Key treats kind and rest as data: Key("store", id) gives
// climate:prod:store:<id> for any id.
//
// Unknown input fails loudly: New returns an error naming the value it got,
// and no value is trimmed, lowercased or defaulted. The package never calls
// log.Fatal or os.Exit; the caller decides how to fail.
//
// To add a house, add its long name and token to houses. To add a stage, add
// the env name to stages. Keep both tables exact; one wrong character would
// mix dev and production keys.
package keyspace

import (
	"fmt"
	"strings"
)

// houses maps a house name to its key token.
var houses = map[string]string{
	"climate-tech":  "climate",
	"lotuss":        "lotus",
	"mall-analytic": "mall",
	"altervim":      "alter",
	"egat":          "egat",
	"inno-team":     "inno",
}

// stages maps an env name to its stage token.
var stages = map[string]string{
	"production":         "prod",
	"production-climate": "prod",
	"production-cpaxtra": "prod",
	"development":        "dev",
	"devremote":          "dev",
	"local":              "local",
	"staging":            "stg",
	"demo":               "demo",
	"nas":                "nas",
	"compare":            "cmp",
	"test":               "test",
}

// KeySpace builds keys for one house and stage. The zero value is not usable.
type KeySpace struct {
	house string
	stage string
}

// StageOf returns the stage token for an env name, exact match only.
func StageOf(env string) (string, bool) {
	s, ok := stages[env]
	return s, ok
}

// New resolves house (a long name or a token) and env into a KeySpace.
func New(house, env string) (KeySpace, error) {
	token, ok := houses[house]
	if !ok {
		for _, t := range houses {
			if t == house {
				token, ok = t, true
				break
			}
		}
	}
	if !ok {
		return KeySpace{}, fmt.Errorf("keyspace: unknown house %q", house)
	}
	stage, ok := StageOf(env)
	if !ok {
		return KeySpace{}, fmt.Errorf("keyspace: unknown env %q", env)
	}
	return KeySpace{house: token, stage: stage}, nil
}

// Prefix returns "<house>:<stage>" without a trailing colon.
func (k KeySpace) Prefix() string {
	k.mustBeValid()
	return k.house + ":" + k.stage
}

// Stage returns the stage token.
func (k KeySpace) Stage() string {
	k.mustBeValid()
	return k.stage
}

// Key builds <prefix>:<ns>:<kind>[:<rest>...]. ns comes from code and panics
// when empty or when it contains ':', '{' or '}'. kind and rest are data
// (for example Key("store", id) with id from a payload) and never panic;
// braces in them are replaced with '_', ':' and empty values are kept.
func (k KeySpace) Key(ns, kind string, rest ...string) string {
	k.mustBeValid()
	checkPart("ns", ns, true)
	var b strings.Builder
	b.WriteString(k.house + ":" + k.stage + ":" + ns + ":" + sanitize(kind))
	for _, r := range rest {
		b.WriteByte(':')
		b.WriteString(sanitize(r))
	}
	return b.String()
}

// TaggedKey builds <prefix>:<ns>:<kind>:{<tag>}. kind and tag may contain ':'
// (for example kind "anomaly:meta") but not braces; each panics when empty or
// when it holds a brace. ns follows the same rule as in Key.
func (k KeySpace) TaggedKey(ns, kind, tag string) string {
	k.mustBeValid()
	checkPart("ns", ns, true)
	checkPart("kind", kind, false)
	checkPart("tag", tag, false)
	return k.house + ":" + k.stage + ":" + ns + ":" + kind + ":{" + tag + "}"
}

func (k KeySpace) mustBeValid() {
	if k.house == "" || k.stage == "" {
		panic("keyspace: zero-value KeySpace used; build it with keyspace.New")
	}
}

func checkPart(name, v string, noColon bool) {
	if v == "" {
		panic(fmt.Sprintf("keyspace: %s must not be empty", name))
	}
	if strings.ContainsAny(v, "{}") {
		panic(fmt.Sprintf("keyspace: %s %q must not contain '{' or '}'", name, v))
	}
	if noColon && strings.Contains(v, ":") {
		panic(fmt.Sprintf("keyspace: %s %q must not contain ':'", name, v))
	}
}

func sanitize(s string) string {
	return strings.NewReplacer("{", "_", "}", "_").Replace(s)
}
