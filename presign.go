package main

import (
	"context"
	"time"
	"fmt"
	"strings"

    "github.com/aws/aws-sdk-go-v2/aws"
    "github.com/aws/aws-sdk-go-v2/service/s3"
    "github.com/bootdotdev/learn-file-storage-s3-golang-starter/internal/database"


)

func generatePresignedURL(s3Client *s3.Client, bucket string, key string, expireTime time.Duration) (string, error) {

	presignClient := s3.NewPresignClient(s3Client)

	request, err := presignClient.PresignGetObject(
		context.Background(), 
		&s3.GetObjectInput{
			Bucket: aws.String(bucket),
			Key: aws.String(key),
		},
		s3.WithPresignExpires(expireTime),
	)

	if err != nil {
		return "", err
	}

	return request.URL, nil
}

func (cfg *apiConfig) dbVideoToSignedVideo(video database.Video) (database.Video, error) {

    if video.VideoURL == nil || *video.VideoURL == "" {
        return video, nil
    }

    parts := strings.SplitN(*video.VideoURL, ",", 2)

    if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
        return video, fmt.Errorf("invalid video URL format")
    }

    bucket := parts[0]
    key := parts[1]

    signedURL, err := generatePresignedURL(
        cfg.s3Client,
        bucket,
        key,
        5*time.Minute,
    )

    if err != nil {
        return video, err
    }

    video.VideoURL = &signedURL

    return video, nil
}