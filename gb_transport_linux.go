package main

import "net/http"

func gbHTTPTransport() http.RoundTripper { return http.DefaultTransport.(*http.Transport).Clone() }
