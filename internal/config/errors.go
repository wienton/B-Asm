/*
 *   Copyright (c) 2026 forgezero-cli
 *
 *   This program is free software: you can redistribute it and/or modify
 *   it under the terms of the GNU General Public License as published by
 *   the Free Software Foundation, either version 3 of the License, or
 *   (at your option) any later version.
 *
 *   This program is distributed in the hope that it will be useful,
 *   but WITHOUT ANY WARRANTY; without even the implied warranty of
 *   MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 *   GNU General Public License for more details.
 *
 *   You should have received a copy of the GNU General Public License
 *   along with this program.  If not, see <https://www.gnu.org/licenses/>.
 */

package config

import (
	"strconv"
	"strings"
)

type ErrorKind uint8

const (
	ErrorNone ErrorKind = iota
	ErrorFileStat
	ErrorFileRead
	ErrorParseTOML
	ErrorParseYAML
	ErrorCyclicInclude
	ErrorIncludeRead
	ErrorInvalidSourceConfig
	ErrorInvalidMode
	ErrorInvalidProfile
	ErrorInvalidToolchain
	ErrorInvalidIsolation
	ErrorInvalidCacheMode
	ErrorMissingSource
	ErrorBuildRuleActionRequired
	ErrorBuildRuleOutputsRequired
	ErrorDuplicateBuildRuleOutput
	ErrorInvalidOverride
	ErrorUnsupportedOverride
	ErrorInvalidConfig
)

type Error struct {
	Kind       ErrorKind
	Detail     string
	Cause      error
	Path       string
	Line       int
	Parameter  string
	Suggestion string
}

func (e Error) Error() string {
	if e.Kind == ErrorNone {
		return ""
	}

	prefix := "[fz] Config Error"
	if e.Path != "" {
		prefix += " " + e.Path
	}
	if e.Line > 0 {
		prefix += " (line " + strconv.Itoa(e.Line) + ")"
	}

	parameter := strings.TrimSpace(e.Parameter)
	if parameter == "" {
		parameter = "config"
	}

	suggestion := strings.TrimSpace(e.Suggestion)
	if suggestion == "" {
		suggestion = "Check the config value and retry."
	}

	if e.Detail != "" {
		detail := strings.TrimSpace(e.Detail)
		if detail != "" {
			return prefix + ": " + parameter + " is invalid. " + detail + " " + suggestion
		}
	}
	if e.Cause != nil {
		cause := strings.TrimSpace(e.Cause.Error())
		if cause != "" {
			return prefix + ": " + parameter + " is invalid. " + cause + " " + suggestion
		}
	}
	return prefix + ": " + parameter + " is invalid. " + suggestion
}

func (e Error) Is(target error) bool {
	switch t := target.(type) {
	case Error:
		return e.Kind == t.Kind
	case *Error:
		return e.Kind == t.Kind
	default:
		return false
	}
}

func (e Error) Unwrap() error {
	return e.Cause
}

func NewError(kind ErrorKind) error {
	return Error{Kind: kind}
}

func NewErrorDetail(kind ErrorKind, detail string) error {
	return Error{Kind: kind, Detail: detail}
}

func NewErrorCause(kind ErrorKind, detail string, cause error) error {
	return Error{Kind: kind, Detail: detail, Cause: cause}
}

func NewErrorLocation(kind ErrorKind, path string, line int, parameter, detail, suggestion string) error {
	return Error{Kind: kind, Path: path, Line: line, Parameter: parameter, Detail: detail, Suggestion: suggestion}
}
