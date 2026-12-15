package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os/exec"
)

func getVideoAspectRatio(filePath string) (string, error) {
	//Prepare ffprobe command
	cmd := exec.Command(
		"ffprobe",
		"-v", "error",
		"-print_format", "json",
		"-show_streams",
		filePath,
	)

	//Capture command output
	var stdout bytes.Buffer
	cmd.Stdout = &stdout

	//Execute command
	err := cmd.Run()
	if err != nil {
		return "", fmt.Errorf("unable to run ffprobe: %w", err)
	}

	//Define JSON structure
	var result struct {
		Streams []struct {
			CodecType string `json:"codec_type"`
			Width     int    `json:"width"`
			Height    int    `json:"height"`
		} `json:"streams"`
	}

	//Parse JSON output
	err = json.Unmarshal(stdout.Bytes(), &result)
	if err != nil {
		return "", fmt.Errorf("unable to parse ffprobe output: %w", err)
	}

	//Find the video stream
	for _, stream := range result.Streams {
		if stream.CodecType != "video" {
			continue
		}

		if stream.Width <= 0 || stream.Height <= 0 {
			return "", fmt.Errorf("invalid video dimensions")
		}

		//Calculate aspect ratio
		ratio := float64(stream.Width) / float64(stream.Height)

		const tolerance = 0.01

		//Determine aspect ratio category
		if math.Abs(ratio-16.0/9.0) < tolerance {
			return "16:9", nil
		}
		if math.Abs(ratio-9.0/16.0) < tolerance {
			return "9:16", nil
		}
		return "other", nil
	}
	return "", fmt.Errorf("no video stream found")

}
