/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package server

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"github.com/PaloMiku/miuno/internal/server/api"
	"github.com/PaloMiku/miuno/internal/server/apierr"
)

func decodeNativeParams(r *http.Request, route api.NativeRoute) (api.Params, []byte, error) {
	params := api.Params{}
	var raw []byte
	if route.Method == http.MethodGet {
		if r.ContentLength != 0 {
			return nil, nil, apierr.NewInvalidParamWithReason("GET does not accept a request body")
		}
		query, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			return nil, nil, NewInvalidParam()
		}
		for key, values := range query {
			if len(values) != 1 {
				return nil, nil, NewInvalidParam()
			}
			params[key] = values[0]
		}
	} else {
		if r.URL.RawQuery != "" {
			return nil, nil, apierr.NewInvalidParamWithReason("send write parameters in the JSON body")
		}
		if r.Body != nil {
			var err error
			raw, err = io.ReadAll(io.LimitReader(r.Body, maxBodySize+1))
			if err != nil {
				return nil, nil, NewInternalError()
			}
		}
		if len(raw) > maxBodySize {
			return nil, nil, NewInvalidParam()
		}
		if len(raw) > 0 {
			contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || contentType != "application/json" {
				return nil, nil, apierr.NewInvalidParamWithReason("send an application/json body")
			}
			if err := json.Unmarshal(raw, &params); err != nil || params == nil {
				return nil, nil, NewInvalidParam()
			}
		}
	}

	return params, raw, applyNativePath(r, route, params)
}

func applyNativePath(r *http.Request, route api.NativeRoute, params api.Params) error {
	if _, hasCredential := params["i"]; hasCredential {
		return apierr.NewInvalidParamWithReason("send credentials in the Authorization header")
	}
	for _, name := range route.PathParams() {
		if _, duplicatesPath := params[name]; duplicatesPath {
			return apierr.NewInvalidParamWithReason("send " + name + " only in the path")
		}
		value := r.PathValue(name)
		if value == "" || value == "." || value == ".." || strings.Contains(value, "/") {
			return NewInvalidParam()
		}
		params[name] = value
	}
	return nil
}
