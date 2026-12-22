//go:build !js

package picture

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"os/exec"
	"strconv"
	"strings"

	"github.com/reynico/fries/burst"
)

// ColorBars returns a 640 × 480 PNG labeled with the station callsign.
func ColorBars(call string) ([]byte, error) {
	return encodePNG(ColorBarsRGBA(call))
}

// RenderTiles returns the received quadrants as a 640 × 480 PNG.
func RenderTiles(tiles [4][]byte, decode func([]byte) (image.Image, error)) ([]byte, error) {
	return encodePNG(RenderTilesRGBA(tiles, decode))
}

func encodePNG(img *image.RGBA, err error) ([]byte, error) {
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	err = png.Encode(&buf, img)
	return buf.Bytes(), err
}

func ffmpeg(ctx context.Context, input []byte, format string, args ...string) ([]byte, error) {
	opts := []string{"-nostdin", "-v", "error", "-threads", "1", "-max_pixels", "24000000", "-f", format, "-i", "pipe:0", "-frames:v", "1", "-threads", "1"}
	opts = append(opts, args...)
	cmd := exec.CommandContext(ctx, "ffmpeg", append(opts, "pipe:1")...)
	cmd.Stdin = bytes.NewReader(input)
	var msg bytes.Buffer
	cmd.Stderr = &msg
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("ffmpeg: %w %.300s", err, strings.TrimSpace(msg.String()))
	}
	if len(out) == 0 {
		return nil, errors.New("ffmpeg returned no image")
	}
	return out, nil
}

const fitCanvas = "scale=640:480:force_original_aspect_ratio=decrease:flags=lanczos"

func toPNG(ctx context.Context, data []byte, format string, args ...string) ([]byte, error) {
	args = append(args, "-pix_fmt", "rgb24", "-c:v", "png", "-f", "image2pipe")
	return ffmpeg(ctx, data, format, args...)
}

// Encode prepares a JPEG or PNG for burst.Transmit using local FFmpeg with libaom-av1.
func Encode(ctx context.Context, input []byte, call string, mode burst.Profile) (burst.Frame, error) {
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(input))
	if err != nil || (kind != "png" && kind != "jpeg") || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 24000000/cfg.Height {
		return burst.Frame{}, errors.New("choose a PNG or JPEG up to 24 megapixels")
	}
	format := kind + "_pipe"
	// FFmpeg applies EXIF rotation. Even a 640 × 480 JPEG may be a portrait.
	if kind == "jpeg" || cfg.Width != 640 || cfg.Height != 480 {
		input, err = toPNG(ctx, input, format, "-vf", fitCanvas)
		if err != nil {
			return burst.Frame{}, err
		}
		format = "png_pipe"
		cfg, err = png.DecodeConfig(bytes.NewReader(input))
		if err != nil {
			return burst.Frame{}, err
		}
	}

	return Fit(cfg.Width, cfg.Height, call, mode, func(w, h int, crop image.Rectangle, crf int) ([]byte, error) {
		var args, filters []string
		if w != cfg.Width || h != cfg.Height {
			filters = append(filters, fmt.Sprintf("scale=%d:%d:flags=lanczos", w, h))
		}
		if crop.Dx() != w || crop.Dy() != h {
			filters = append(filters, "format=rgb24", fmt.Sprintf("crop=%d:%d:%d:%d", crop.Dx(), crop.Dy(), crop.Min.X, crop.Min.Y))
		}
		if len(filters) != 0 {
			args = append(args, "-vf", strings.Join(filters, ","))
		}
		pix, speed := "gbrp", "4"
		if crf > 0 {
			pix = "yuv420p"
		} else if crop.Dx() != w {
			speed = "1"
		}
		args = append(args, "-c:v", "libaom-av1", "-cpu-used", speed, "-still-picture", "1",
			"-b:v", "0", "-crf", strconv.Itoa(crf), "-pix_fmt", pix, "-f", "obu")
		return ffmpeg(ctx, input, format, args...)
	})
}

// Decode renders a received frame as a 640 × 480 PNG using local FFmpeg.
func Decode(ctx context.Context, f burst.Frame) ([]byte, error) {
	if f.Mode == burst.QPSK {
		return RenderTiles(f.Tiles, func(b []byte) (image.Image, error) {
			raw, err := toPNG(ctx, b, "obu")
			if err != nil {
				return nil, err
			}
			return png.Decode(bytes.NewReader(raw))
		})
	}
	out, err := toPNG(ctx, f.Payload, "obu")
	if err != nil {
		return nil, err
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(out))
	if err != nil || cfg.Width > 640 || cfg.Height > 480 {
		return nil, errors.New("invalid frame dimensions")
	}
	if cfg.Width == 640 && cfg.Height == 480 {
		return out, nil
	}
	return toPNG(ctx, out, "png_pipe", "-vf", fitCanvas+",pad=640:480:(ow-iw)/2:(oh-ih)/2")
}
