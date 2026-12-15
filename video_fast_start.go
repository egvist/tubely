package main

import (
    "fmt"
    "os"
    "os/exec"
)

func processVideoForFastStart(filePath string) (string, error) {
    outputPath := filePath + ".processing"

    cmd := exec.Command(
        "ffmpeg",
        "-i", filePath,
        "-c", "copy",
        "-movflags", "faststart",
        "-f", "mp4",
        outputPath,
    )

    err := cmd.Run()
    if err != nil {
        os.Remove(outputPath)

        return "", fmt.Errorf(
            "unable to process video for fast start: %w",
            err,
        )
    }

    return outputPath, nil
}