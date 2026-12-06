package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const uploadsPerMinute = 12
const maxToolImage = 5 << 20
const maxMCPBody = ((maxToolImage+2)/3)*4 + (256 << 10)

type imageInput struct {
	ImageURL string `json:"image_url,omitempty" jsonschema:"A direct public HTTPS JPEG or PNG URL. Supply exactly one of image_url and data_base64."`
	Data     string `json:"data_base64,omitempty" jsonschema:"Standard base64 of the JPEG or PNG file, without a data URI prefix. Up to 5 MiB decoded."`
}

type uploadedImage struct {
	MediaID     string `json:"media_id"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
}

func (a *Service) registerImageUpload(server *mcp.Server, limits *limiter) {
	tool := &mcp.Tool{
		Name:        "upload_image",
		Description: "Store a JPEG or PNG up to 5 MiB for the authenticated publishing principal. Supply a direct image_url when available or data_base64. Use the returned media_id in preview_post, publish_now or schedule_post. Uploading never sends a message.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: new(bool)},
	}
	mcp.AddTool(server, tool, func(ctx context.Context, _ *mcp.CallToolRequest, input imageInput) (*mcp.CallToolResult, uploadedImage, error) {
		p := actor(ctx)
		if !limits.allow("upload:"+p.ID, uploadsPerMinute) {
			return nil, uploadedImage{}, errors.New("upload rate limit reached; retry in one minute")
		}
		result, err := a.uploadImage(ctx, p, input)
		if err != nil {
			_, message := publicError(err)
			return nil, uploadedImage{}, errors.New(message)
		}
		return nil, result, nil
	})
}

func (a *Service) uploadImage(ctx context.Context, p Principal, in imageInput) (uploadedImage, error) {
	var result uploadedImage
	if !p.Publish || len(p.Accounts) == 0 {
		return result, ErrForbidden
	}
	if (in.Data == "") == (in.ImageURL == "") {
		return result, invalid("supply exactly one of image_url or data_base64")
	}
	var data []byte
	var err error
	if in.ImageURL != "" {
		u, parseErr := url.Parse(in.ImageURL)
		if parseErr != nil || len(in.ImageURL) > 8192 || !validURL(in.ImageURL) || (!a.C.PublicPreviews && !a.C.PreviewHosts[strings.ToLower(u.Hostname())]) {
			return result, invalid("image_url requires an approved public HTTPS URL")
		}
		ctxFetch, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		resp, e := previewResponse(ctxFetch, in.ImageURL)
		if e != nil {
			return result, invalid("could not fetch image_url. Use a direct public HTTPS image or data_base64")
		}
		defer resp.Body.Close()
		data, err = io.ReadAll(io.LimitReader(resp.Body, maxToolImage+1))
		if err != nil {
			return result, invalid("could not read the image")
		}
	} else {
		if len(in.Data) > base64.StdEncoding.EncodedLen(maxToolImage) {
			return result, invalid("image exceeds 5 MiB")
		}
		data, err = base64.StdEncoding.Strict().DecodeString(in.Data)
		if err != nil {
			return result, invalid("invalid standard base64")
		}
	}
	if len(data) > maxToolImage {
		return result, invalid("image exceeds 5 MiB")
	}
	_, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") {
		return result, invalid("upload_image requires a JPEG or PNG image")
	}
	m, err := a.S.upload(ctx, p, bytes.NewReader(data))
	if err != nil {
		return result, err
	}
	return uploadedImage{MediaID: m.ID, ContentType: m.MIME, Size: m.Size, SHA256: m.SHA}, nil
}
