package domain

import "errors"

var ErrAuthorExecutionUnsupportedParameters = errors.New("author execution parameters exceed frozen model support")
