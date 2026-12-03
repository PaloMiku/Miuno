/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package storage

import (
	"context"
	"errors"
	"net/textproto"
	"os"
	"testing"

	"github.com/PaloMiku/miuno/internal/objectstorage"
	publicstorage "github.com/PaloMiku/miuno/pkg/storage"
	"github.com/pkg/sftp"
)

func TestStorageErrorsKeepClassificationCauseAndContext(t *testing.T) {
	underlying := os.ErrNotExist
	err := localError("open object", underlying)
	if !errors.Is(err, publicstorage.ErrObjectNotFound) || !errors.Is(err, underlying) {
		t.Fatalf("mapped error = %v", err)
	}
	var operation *publicstorage.OperationError
	if !errors.As(err, &operation) || operation.Provider != "local" || operation.Operation != "open object" {
		t.Fatalf("operation context = %+v", operation)
	}
}

func TestProviderErrorsMapQuotaAndRetainUnknownCause(t *testing.T) {
	quota := s3Error(objectstorage.StatusError(507), "put object")
	if !errors.Is(quota, ErrQuotaExceeded) || !errors.Is(quota, objectstorage.StatusError(507)) {
		t.Fatalf("quota error = %v", quota)
	}
	unknown := s3Error(objectstorage.StatusError(418), "read object")
	if errors.Is(unknown, ErrOperation) {
		t.Fatalf("unknown status was misclassified: %v", unknown)
	}
	var operation *publicstorage.OperationError
	if !errors.As(unknown, &operation) || operation.Provider != "s3" || operation.Operation != "read object" {
		t.Fatalf("unknown operation context = %+v", operation)
	}
	if !errors.Is(unknown, objectstorage.StatusError(418)) {
		t.Fatalf("unknown status cause was lost: %v", unknown)
	}
}

func TestSFTPStatusErrorsUseProtocolCodes(t *testing.T) {
	missing := &sftp.StatusError{Code: uint32(sftp.ErrSSHFxNoSuchFile)}
	if err := mapSFTPError(context.Background(), missing); !errors.Is(err, ErrNotFound) || !errors.Is(err, missing) {
		t.Fatalf("missing error = %v", err)
	}
	denied := &sftp.StatusError{Code: uint32(sftp.ErrSSHFxPermissionDenied)}
	if err := mapSFTPError(context.Background(), denied); !errors.Is(err, ErrAuth) || !errors.Is(err, denied) {
		t.Fatalf("permission error = %v", err)
	}
	unsupported := &sftp.StatusError{Code: uint32(sftp.ErrSSHFxOpUnsupported)}
	if err := mapSFTPError(context.Background(), unsupported); !errors.Is(err, ErrUnsupported) || !errors.Is(err, unsupported) {
		t.Fatalf("unsupported error = %v", err)
	}
}

func TestProtocolQuotaErrorsAreClassified(t *testing.T) {
	ftpQuota := &textproto.Error{Code: 552, Msg: "storage allocation exceeded"}
	if err := mapFTPError(context.Background(), ftpQuota); !errors.Is(err, ErrQuotaExceeded) || !errors.Is(err, ftpQuota) {
		t.Fatalf("FTPS quota error = %v", err)
	}
	if err := webdavStatus(507); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("WebDAV quota error = %v", err)
	}
	ftpUnavailable := &textproto.Error{Code: 550, Msg: "unavailable"}
	if err := mapFTPError(context.Background(), ftpUnavailable); errors.Is(err, ErrNotFound) || errors.Is(err, ErrAuth) {
		t.Fatalf("ambiguous FTP status was misclassified: %v", err)
	}
}
