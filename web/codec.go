package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"log"
	"os/exec"
	"strconv"
)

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
	if err != nil || len(out) == 0 {
		log.Printf("ffmpeg: %v %.300s", err, msg.String())
		return nil, errors.New("image codec failed")
	}
	return out, nil
}

const fitCanvas = "scale=640:480:force_original_aspect_ratio=decrease:flags=lanczos"

func toPNG(ctx context.Context, data []byte, format string, args ...string) ([]byte, error) {
	args = append(args, "-pix_fmt", "rgb24", "-c:v", "png", "-f", "image2pipe")
	return ffmpeg(ctx, data, format, args...)
}

type picture struct {
	stream  []byte
	setting string
}

func compress(ctx context.Context, input []byte, limit int) (picture, error) {
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(input))
	if err != nil || (kind != "png" && kind != "jpeg") || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 24000000/cfg.Height {
		return picture{}, errors.New("choose a PNG or JPEG up to 24 megapixels")
	}
	format := kind + "_pipe"
	// Resize large phone photos once before trying different AV1 settings.
	if cfg.Width != 640 || cfg.Height != 480 {
		input, err = toPNG(ctx, input, format, "-vf", fitCanvas)
		if err != nil {
			return picture{}, err
		}
		format = "png_pipe"
		cfg, err = png.DecodeConfig(bytes.NewReader(input))
		if err != nil {
			return picture{}, err
		}
	}

	// Try lossless RGB first. Limit quantization before reducing the dimensions.
	const fullSize, maxCRF = 40, 52
	try := func(crf, size int) (picture, error) {
		w := max(1, (cfg.Width*size+fullSize/2)/fullSize)
		h := max(1, (cfg.Height*size+fullSize/2)/fullSize)
		var args []string
		if size < fullSize {
			args = append(args, "-vf", fmt.Sprintf("scale=%d:%d:flags=lanczos", w, h))
		}
		pix, setting := "gbrp", "lossless"
		if crf > 0 {
			pix, setting = "yuv420p", fmt.Sprintf("CRF %d", crf)
		}
		args = append(args, "-c:v", "libaom-av1", "-cpu-used", "4", "-still-picture", "1",
			"-b:v", "0", "-crf", strconv.Itoa(crf), "-pix_fmt", pix, "-f", "obu")
		stream, err := ffmpeg(ctx, input, format, args...)
		return picture{stream, fmt.Sprintf("%d x %d / %s", w, h, setting)}, err
	}
	best, err := try(0, fullSize)
	if err != nil || len(best.stream) <= limit {
		return best, err
	}

	// Find the largest size that fits, then spend any spare bytes on quality.
	size := fullSize
	best, err = try(maxCRF, size)
	if err != nil {
		return picture{}, err
	}
	if len(best.stream) > limit {
		size = 0
		for upper := fullSize; upper-size > 1; {
			mid := (size + upper) / 2
			p, err := try(maxCRF, mid)
			if err != nil {
				return picture{}, err
			}
			if len(p.stream) <= limit {
				size = mid
				best = p
			} else {
				upper = mid
			}
		}
		if size == 0 {
			return picture{}, fmt.Errorf("cannot fit image in %d bytes", limit)
		}
	}
	for low, high := -1, maxCRF; low+1 < high; {
		mid := (high + low) / 2
		p, err := try(mid, size)
		if err != nil {
			return picture{}, err
		}
		if len(p.stream) <= limit {
			high = mid
			best = p
		} else {
			low = mid
		}
	}
	return best, nil
}

func decompress(ctx context.Context, data []byte) ([]byte, error) {
	format := "obu"
	// Older frames used JPEG XL, either a codestream or a container.
	if bytes.HasPrefix(data, []byte{0xff, 0x0a}) || bytes.HasPrefix(data, []byte("\x00\x00\x00\x0cJXL ")) {
		format = "jpegxl_pipe"
	}
	out, err := toPNG(ctx, data, format)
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
