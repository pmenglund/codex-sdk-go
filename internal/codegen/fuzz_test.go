package main

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

func FuzzSchemaUnion(f *testing.F) {
	for _, seed := range []string{
		`{"required":["id","sessionId"],"oneOf":[{"properties":{"type":{"enum":["started"]}},"required":["type"]},{"properties":{"type":{"enum":["closed"]}},"required":["type","outcome"]}]}`,
		`{"oneOf":[{"properties":{"type":{"enum":["usageLimitExceeded"]}},"required":["type","limitId"]}]}`,
		`{"oneOf":[{"properties":{"type":{"enum":["image"]}},"required":["type"],"anyOf":[{"required":["url"]},{"required":["fileId"]}]}]}`,
		`{"oneOf":[{"properties":{"type":{"enum":["image"]}},"anyOf":[{"$ref":"#/definitions/Image"}]}]}`,
		`{"oneOf":[{"properties":{"type":{"enum":["same"]}}},{"properties":{"type":{"enum":["same"]}}}]}`,
		`{"oneOf":[{"properties":{"kind":{"enum":["future"]}}}]}`,
		`{}`,
		`{`,
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		union, ok, err := parseDiscriminatedUnion("FuzzUnion", data)
		if !json.Valid(data) {
			if err == nil {
				t.Fatal("accepted invalid schema JSON")
			}
			return
		}
		if err != nil || !ok {
			return
		}
		if union.Name != "FuzzUnion" || len(union.Kinds) == 0 || !slices.IsSorted(union.Kinds) {
			t.Fatalf("invalid parsed union: %#v", union)
		}
		for index, kind := range union.Kinds {
			if index > 0 && union.Kinds[index-1] == kind {
				t.Fatalf("duplicate union kind %q", kind)
			}
			if !slices.IsSorted(union.Required[kind]) {
				t.Fatalf("unsorted required fields for %q", kind)
			}
			for _, alternative := range union.RequiredAlternatives[kind] {
				if len(alternative) == 0 || !slices.IsSorted(alternative) {
					t.Fatalf("invalid required alternative for %q: %q", kind, alternative)
				}
			}
		}
		again, againOK, againErr := parseDiscriminatedUnion("FuzzUnion", data)
		if againErr != nil || !againOK || !reflect.DeepEqual(union, again) {
			t.Fatalf("union parsing changed between runs: %#v and %#v, error %v", union, again, againErr)
		}
	})
}
