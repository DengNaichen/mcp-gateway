package sailpalette

import (
	"reflect"
	"regexp"
	"testing"
)

var hexColor = regexp.MustCompile(`^#[0-9a-f]{6}([0-9a-f]{2})?$`)

// Every renderer parses these strings itself (the desktop panics on a bad
// one), so each color must be lowercase #rrggbb or #rrggbbaa.
func TestColorsAreHex(t *testing.T) {
	for name, p := range map[string]Palette{"Light": Light, "Dark": Dark} {
		checkColors(t, name, reflect.ValueOf(p))
	}
}

func checkColors(t *testing.T, path string, v reflect.Value) {
	t.Helper()
	switch v.Kind() {
	case reflect.String:
		if !hexColor.MatchString(v.String()) {
			t.Errorf("%s = %q, want #rrggbb or #rrggbbaa", path, v.String())
		}
	case reflect.Struct:
		for i := range v.NumField() {
			checkColors(t, path+"."+v.Type().Field(i).Name, v.Field(i))
		}
	case reflect.Slice:
		if v.Len() == 0 {
			t.Errorf("%s is empty", path)
		}
		for i := range v.Len() {
			checkColors(t, path+"["+string(rune('0'+i))+"]", v.Index(i))
		}
	}
}
