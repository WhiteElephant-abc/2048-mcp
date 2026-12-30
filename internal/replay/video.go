package replay

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
)

type Video struct {
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	renderer  *Renderer
	fps       int
	nextFrame int
}

func NewVideo(out string, width, height, fps int, theme Theme) (*Video, error) {
	if width < 64 || height < 64 || width%2 != 0 || height%2 != 0 {
		return nil, fmt.Errorf("video width and height must be even and at least 64")
	}
	if fps < 1 || fps > 120 {
		return nil, fmt.Errorf("fps must be between 1 and 120")
	}
	renderer, err := NewRenderer(width, height, theme)
	if err != nil {
		return nil, err
	}

	args := []string{
		"-hide_banner",
		"-loglevel", "error",
		"-y",
		"-f", "rawvideo",
		"-pixel_format", "rgba",
		"-video_size", strconv.Itoa(width) + "x" + strconv.Itoa(height),
		"-framerate", strconv.Itoa(fps),
		"-i", "-",
		"-an",
		"-c:v", "libx264",
		"-preset", "veryfast",
		"-crf", "20",
		"-pix_fmt", "yuv420p",
		"-movflags", "+faststart",
		out,
	}
	cmd := exec.Command("ffmpeg", args...)
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start ffmpeg: %w", err)
	}
	return &Video{
		cmd:      cmd,
		stdin:    stdin,
		renderer: renderer,
		fps:      fps,
	}, nil
}

func (v *Video) Frames() int {
	return v.nextFrame
}

func (v *Video) AddStep(step *Step) error {
	for {
		tMs := float64(v.nextFrame) * 1000 / float64(v.fps)
		if tMs >= float64(step.EndMs) {
			break
		}
		local := tMs - float64(step.StartMs)
		if local < 0 {
			local = 0
		}
		img := v.renderer.Draw(step, local)
		if _, err := v.stdin.Write(img.Pix); err != nil {
			return fmt.Errorf("write video frame: %w", err)
		}
		v.nextFrame++
	}
	return nil
}

func (v *Video) Close() error {
	if err := v.stdin.Close(); err != nil {
		waitErr := v.cmd.Wait()
		if waitErr != nil {
			return fmt.Errorf("ffmpeg: %w", waitErr)
		}
		return err
	}
	if err := v.cmd.Wait(); err != nil {
		return fmt.Errorf("ffmpeg: %w", err)
	}
	return nil
}

func (v *Video) Abort() {
	_ = v.stdin.Close()
	if v.cmd.Process != nil {
		_ = v.cmd.Process.Kill()
	}
	_ = v.cmd.Wait()
}
