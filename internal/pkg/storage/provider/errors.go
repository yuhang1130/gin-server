package provider

import "errors"

var (
	ErrObjectNotFound       = errors.New("storage: object not found")
	ErrObjectAlreadyExists  = errors.New("storage: object already exists")
	ErrInvalidKey           = errors.New("storage: invalid object key")
	ErrInvalidProvider      = errors.New("storage: invalid provider")
	ErrProviderNotSupported = errors.New("storage: provider not supported")
	ErrUploadFailed         = errors.New("storage: upload failed")
	ErrDownloadFailed       = errors.New("storage: download failed")
	ErrDeleteFailed         = errors.New("storage: delete failed")
	ErrConnectionFailed     = errors.New("storage: connection failed")
	ErrInvalidCredentials   = errors.New("storage: invalid credentials")
	ErrBucketNotFound       = errors.New("storage: bucket not found")
	ErrPermissionDenied     = errors.New("storage: permission denied")
)
