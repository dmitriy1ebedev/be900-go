package be900

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"net/url"
)

const firmwareConfigForm = "admin/firmware?form=config"

func (r *Router) configFile(ctx context.Context, operation string, data []byte) ([]byte, error) {
	if r.stok == "" {
		return nil, errors.New("BE900 not authenticated")
	}
	if operation != "backup" && !r.writes {
		return nil, errors.New("BE900 production restore disabled")
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("operation", operation); err != nil {
		return nil, err
	}
	if operation == "restore" {
		part, err := writer.CreateFormFile("file", "config.bin")
		if err != nil {
			return nil, err
		}
		if _, err = part.Write(data); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return r.post(ctx, "admin/firmware?form=config_multipart", body.String(), writer.FormDataContentType())
}

// Backup downloads the router's native configuration backup. The firmware
// requires a configuration check before the transfer; the file is opaque
// bytes and must be stored with mode 0600 by the caller.
func (r *Router) Backup(ctx context.Context) ([]byte, error) {
	if _, err := r.Request(ctx, firmwareConfigForm, url.Values{"operation": {"check"}}); err != nil {
		return nil, fmt.Errorf("BE900 backup preflight: %w", err)
	}
	raw, err := r.configFile(ctx, "backup", nil)
	if err != nil {
		return nil, err
	}
	trim := bytes.TrimSpace(raw)
	if len(trim) < 32 || trim[0] == '{' || trim[0] == '<' {
		return nil, errors.New("BE900 did not return a native configuration backup")
	}
	return raw, nil
}

// Restore uploads a native configuration backup. It refuses unless writes
// are armed. Lane keeps the snapshot digest, rollback and journal around it.
func (r *Router) Restore(ctx context.Context, data []byte) error {
	raw, err := r.configFile(ctx, "restore", data)
	if err != nil {
		return err
	}
	_, err = decodeEnvelope(raw)
	return err
}
