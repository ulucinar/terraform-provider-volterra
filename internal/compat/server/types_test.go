package server

import "testing"

func TestObjectFormatWireValues(t *testing.T) {
	tests := map[ObjectFormat]int32{
		DefaultForm:          0,
		CreateRequestForm:    1,
		ReplaceRequestForm:   2,
		StatusForm:           3,
		GetSpecForm:          4,
		ReferringObjectsForm: 5,
		BrokenRefsForm:       6,
	}
	for format, want := range tests {
		if got := int32(format); got != want {
			t.Errorf("format %v has wire value %d, want %d", format, got, want)
		}
	}
}
