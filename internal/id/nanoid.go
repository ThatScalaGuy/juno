// Package id provides unique identifier generation using nanoid.
// These IDs are used for jobs and request tracing.
package id

import gonanoid "github.com/matoous/go-nanoid/v2"

func New() string {
	id, err := gonanoid.New()
	if err != nil {
		return gonanoid.Must()
	}
	return id
}
