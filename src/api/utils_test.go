package main

import (
	"reflect"
	"testing"
)

func TestGetFirstNCells(t *testing.T) {
	tests := []struct {
		name     string
		slice    []string
		n        int
		expected []string
	}{
		{
			name:     "normal case - get first 3 elements",
			slice:    []string{"a", "b", "c", "d", "e"},
			n:        3,
			expected: []string{"a", "b", "c"},
		},
		{
			name:     "n equals slice length",
			slice:    []string{"a", "b", "c"},
			n:        3,
			expected: []string{"a", "b", "c"},
		},
		{
			name:     "n greater than slice length",
			slice:    []string{"a", "b"},
			n:        5,
			expected: []string{"a", "b"},
		},
		{
			name:     "n is zero",
			slice:    []string{"a", "b", "c"},
			n:        0,
			expected: []string{},
		},
		{
			name:     "n is negative",
			slice:    []string{"a", "b", "c"},
			n:        -1,
			expected: []string{},
		},
		{
			name:     "empty slice",
			slice:    []string{},
			n:        3,
			expected: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := GetFirstNCells(tt.slice, tt.n)
			if !reflect.DeepEqual(result, tt.expected) {
				t.Errorf("GetFirstNCells(%v, %d) = %v; want %v", tt.slice, tt.n, result, tt.expected)
			}
		})
	}
}

func TestClamp(t *testing.T) {
	tests := []struct {
		name     string
		value    int
		minVal   int
		maxVal   int
		expected int
	}{
		{
			name:     "value within range",
			value:    5,
			minVal:   1,
			maxVal:   10,
			expected: 5,
		},
		{
			name:     "value below minimum",
			value:    -5,
			minVal:   1,
			maxVal:   10,
			expected: 1,
		},
		{
			name:     "value above maximum",
			value:    15,
			minVal:   1,
			maxVal:   10,
			expected: 10,
		},
		{
			name:     "value equals minimum",
			value:    1,
			minVal:   1,
			maxVal:   10,
			expected: 1,
		},
		{
			name:     "value equals maximum",
			value:    10,
			minVal:   1,
			maxVal:   10,
			expected: 10,
		},
		{
			name:     "zero values",
			value:    0,
			minVal:   0,
			maxVal:   0,
			expected: 0,
		},
		{
			name:     "negative range",
			value:    -5,
			minVal:   -10,
			maxVal:   -1,
			expected: -5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Clamp(tt.value, tt.minVal, tt.maxVal)
			if result != tt.expected {
				t.Errorf("Clamp(%d, %d, %d) = %d; want %d", tt.value, tt.minVal, tt.maxVal, result, tt.expected)
			}
		})
	}
}
