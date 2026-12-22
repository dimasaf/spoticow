package testutil

import "net/http"

const TrackID = "aB12345678901234567890"

type TransportFunc func(*http.Request) (*http.Response, error)

func (f TransportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
