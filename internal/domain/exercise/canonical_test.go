package exercise

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var canonicalNow = time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)

type canonicalInput struct {
	id      string
	name    LocalizedName
	summary LocalizedName
	level   Difficulty
	core    []string
	scale   map[Difficulty]string
}

func validCanonicalInput() canonicalInput {
	return canonicalInput{
		id:      "id-1",
		name:    LocalizedName{EN: "URL shortener", PT: "Encurtador de URL"},
		summary: LocalizedName{EN: "Short links.", PT: "Links curtos."},
		level:   DifficultyBeginner,
		core:    []string{"Create a short URL", "Redirect it"},
		scale: map[Difficulty]string{
			DifficultyBeginner:     "10 million URLs",
			DifficultyIntermediate: "1 billion URLs",
			DifficultyAdvanced:     "1 billion URLs in several regions",
		},
	}
}

func (in canonicalInput) build() (CanonicalProblem, error) {
	return NewCanonicalProblem(in.id, in.name, in.summary, in.level, in.core, in.scale, canonicalNow)
}

func TestNewCanonicalProblem_BuildsAValidProblem(t *testing.T) {
	in := validCanonicalInput()

	problem, err := in.build()

	require.NoError(t, err)
	assert.Equal(t, "id-1", problem.ID)
	assert.Equal(t, in.name, problem.Name)
	assert.Equal(t, in.summary, problem.Summary)
	assert.Equal(t, DifficultyBeginner, problem.Level)
	assert.Equal(t, in.core, problem.Core)
	assert.Equal(t, in.scale, problem.Scale)
	assert.Equal(t, canonicalNow, problem.CreatedAt)
}

func TestNewCanonicalProblem_TrimsTheTexts(t *testing.T) {
	in := validCanonicalInput()
	in.name = LocalizedName{EN: "  URL shortener ", PT: " Encurtador "}
	in.summary = LocalizedName{EN: " S ", PT: " P "}
	in.core = []string{" a ", " b "}
	in.scale[DifficultyBeginner] = "  small "

	problem, err := in.build()

	require.NoError(t, err)
	assert.Equal(t, LocalizedName{EN: "URL shortener", PT: "Encurtador"}, problem.Name)
	assert.Equal(t, LocalizedName{EN: "S", PT: "P"}, problem.Summary)
	assert.Equal(t, []string{"a", "b"}, problem.Core)
	assert.Equal(t, "small", problem.Scale[DifficultyBeginner])
}

func TestNewCanonicalProblem_CopiesTheCallersData(t *testing.T) {
	in := validCanonicalInput()
	problem, err := in.build()
	require.NoError(t, err)

	in.core[0] = "changed"
	in.scale[DifficultyBeginner] = "changed"

	assert.Equal(t, "Create a short URL", problem.Core[0])
	assert.Equal(t, "10 million URLs", problem.Scale[DifficultyBeginner])
}

func TestNewCanonicalProblem_RejectsAnInvalidProblem(t *testing.T) {
	cases := map[string]func(*canonicalInput){
		"blank id":                   func(in *canonicalInput) { in.id = " " },
		"blank english name":         func(in *canonicalInput) { in.name.EN = " " },
		"blank portuguese name":      func(in *canonicalInput) { in.name.PT = "" },
		"blank english summary":      func(in *canonicalInput) { in.summary.EN = "" },
		"blank portuguese summary":   func(in *canonicalInput) { in.summary.PT = " " },
		"unknown level":              func(in *canonicalInput) { in.level = "EXPERT" },
		"empty level":                func(in *canonicalInput) { in.level = "" },
		"one core line":              func(in *canonicalInput) { in.core = []string{"a"} },
		"five core lines":            func(in *canonicalInput) { in.core = []string{"a", "b", "c", "d", "e"} },
		"blank core line":            func(in *canonicalInput) { in.core = []string{"a", " "} },
		"missing beginner scale":     func(in *canonicalInput) { delete(in.scale, DifficultyBeginner) },
		"blank intermediate scale":   func(in *canonicalInput) { in.scale[DifficultyIntermediate] = " " },
		"missing advanced scale":     func(in *canonicalInput) { delete(in.scale, DifficultyAdvanced) },
		"scale for an unknown level": func(in *canonicalInput) { in.scale["EXPERT"] = "x" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			in := validCanonicalInput()
			mutate(&in)

			_, err := in.build()

			assert.ErrorIs(t, err, ErrInvalidCanonicalProblem)
		})
	}
}

func TestNewCanonicalProblem_AcceptsTheCoreBounds(t *testing.T) {
	for _, core := range [][]string{{"a", "b"}, {"a", "b", "c", "d"}} {
		in := validCanonicalInput()
		in.core = core

		_, err := in.build()

		assert.NoError(t, err, len(core))
	}
}

func TestNewCanonicalProblem_NamesTheFailingField(t *testing.T) {
	cases := map[string]func(*canonicalInput){
		"id":      func(in *canonicalInput) { in.id = "" },
		"name":    func(in *canonicalInput) { in.name.PT = "" },
		"summary": func(in *canonicalInput) { in.summary.EN = "" },
		"level":   func(in *canonicalInput) { in.level = "" },
		"core":    func(in *canonicalInput) { in.core = []string{"a", ""} },
		"scale":   func(in *canonicalInput) { delete(in.scale, DifficultyAdvanced) },
	}
	for field, mutate := range cases {
		t.Run(field, func(t *testing.T) {
			in := validCanonicalInput()
			mutate(&in)

			_, err := in.build()

			var invalid *InvalidCanonicalProblemError
			require.ErrorAs(t, err, &invalid)
			assert.Equal(t, field, invalid.Field)
		})
	}
}

func TestNewCanonicalProblem_NamesTheFailingRule(t *testing.T) {
	in := validCanonicalInput()
	in.core = []string{"a"}

	_, err := in.build()

	assert.ErrorContains(t, err, "core")
}

func TestCanonicalProblemNameKey_IgnoresCaseAndSurroundingSpaces(t *testing.T) {
	assert.Equal(t, CanonicalProblemNameKey("url shortener"), CanonicalProblemNameKey("  URL Shortener "))
	assert.NotEqual(t, CanonicalProblemNameKey("a"), CanonicalProblemNameKey("b"))
}

func TestCanonicalProblemNameKey_FoldsLikeEqualFold(t *testing.T) {
	// "ſ" (long s) and "K" (Kelvin sign) fold to "s" and "k" but strings.ToLower keeps them apart
	for _, pair := range [][2]string{{"Search", "ſearch"}, {"Kafka", "\u212Aafka"}, {"straße", "STRASSE"}} {
		same := strings.EqualFold(pair[0], pair[1])
		assert.Equal(t, same, CanonicalProblemNameKey(pair[0]) == CanonicalProblemNameKey(pair[1]), pair)
	}
}

func TestLocalizedName_For(t *testing.T) {
	name := LocalizedName{EN: "Rate limiter", PT: "Limitador de taxa"}

	assert.Equal(t, "Limitador de taxa", name.For("pt"))
	assert.Equal(t, "Rate limiter", name.For("en"))
	assert.Equal(t, "Rate limiter", name.For(""))
}
