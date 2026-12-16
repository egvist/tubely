package main

import (
    "crypto/rand"
    "encoding/hex"
    "fmt"
    "io"
    "mime"
    "net/http"
    "os"

    "github.com/aws/aws-sdk-go-v2/aws"
    "github.com/aws/aws-sdk-go-v2/service/s3"
    "github.com/bootdotdev/learn-file-storage-s3-golang-starter/internal/auth"
    "github.com/google/uuid"
)

func (cfg *apiConfig) handlerUploadVideo(w http.ResponseWriter, r *http.Request) {
    // Set upload limit to 1 GiB
    const maxUploadSize = 1 << 30

    r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)

    // Parse video ID
    videoIDString := r.PathValue("videoID")
    videoID, err := uuid.Parse(videoIDString)
    if err != nil {
        respondWithError(w, http.StatusBadRequest, "Invalid ID", err)
        return
    }

    // Get JWT
    token, err := auth.GetBearerToken(r.Header)
    if err != nil {
        respondWithError(w, http.StatusUnauthorized, "Couldn't find JWT", err)
        return
    }

    // Validate JWT
    userID, err := auth.ValidateJWT(token, cfg.jwtSecret)
    if err != nil {
        respondWithError(w, http.StatusUnauthorized, "Couldn't validate JWT", err)
        return
    }

    // Get video metadata
    video, err := cfg.db.GetVideo(videoID)
    if err != nil {
        respondWithError(w, http.StatusNotFound, "Couldn't find video", err)
        return
    }

    // Check video ownership
    if video.UserID != userID {
        respondWithError(w, http.StatusUnauthorized, "Not authorized to update this video", nil)
        return
    }

    // Parse multipart form
    const maxMemory = 10 << 20

    err = r.ParseMultipartForm(maxMemory)
    if err != nil {
        respondWithError(w, http.StatusBadRequest, "Unable to parse multipart form", err)
        return
    }

    // Clean up multipart temporary files
    defer r.MultipartForm.RemoveAll()

    // Get uploaded video
    file, header, err := r.FormFile("video")
    if err != nil {
        respondWithError(w, http.StatusBadRequest, "Unable to parse form file", err)
        return
    }
    defer file.Close()

    // Get MIME type
    mediaType := header.Header.Get("Content-Type")

    mimeMediaType, _, err := mime.ParseMediaType(mediaType)
    if err != nil {
        respondWithError(w, http.StatusBadRequest, "Invalid media type", err)
        return
    }

    // Validate video format
    if mimeMediaType != "video/mp4" {
        respondWithError(w, http.StatusBadRequest, "Unsupported video type", nil)
        return
    }

    // Create temporary file
    tempFile, err := os.CreateTemp("", "tubely-upload-*.mp4")
    if err != nil {
        respondWithError(w, http.StatusInternalServerError, "Unable to create temporary file", err)
        return
    }

    defer os.Remove(tempFile.Name())
    defer tempFile.Close()

    // Copy uploaded video to temporary file
    _, err = io.Copy(tempFile, file)
    if err != nil {
        respondWithError(w, http.StatusInternalServerError, "Unable to copy video", err)
        return
    }

    aspectRatio, err := getVideoAspectRatio(tempFile.Name())
    if err != nil {
        respondWithError(w, http.StatusInternalServerError, "Unable to determine video aspect ratio", err)
        return
    }

    var prefix string

    switch aspectRatio {
    case "16:9":
        prefix = "landscape"
    case "9:16":
        prefix = "portrait"
    default:
        prefix = "other"
    }

    //Process video for fast start
    processedPath, err := processVideoForFastStart(tempFile.Name())
    if err != nil {
        respondWithError(w, http.StatusInternalServerError, "Unable to process video for fast start", err)
        return
    }
    defer os.Remove(processedPath)

    //Open processed video
    processedFile, err := os.Open(processedPath)
    if err != nil {
        respondWithError(w, http.StatusInternalServerError, "Unable to oppen processed video", err)
        return
    }
    defer processedFile.Close()

    // Reset file pointer
    /* Unnecessary since we use os.Open with processed file and not using tempfile anymore
    _, err = tempFile.Seek(0, io.SeekStart)
    if err != nil {
        respondWithError(w, http.StatusInternalServerError, "Unable to seek temporary file", err)
        return
    }
    */
    // Generate random object key
    randomBytes := make([]byte, 32)

    _, err = rand.Read(randomBytes)
    if err != nil {
        respondWithError(w, http.StatusInternalServerError, "Unable to generate random file name", err)
        return
    }

    fileKey := fmt.Sprintf("%s/%s.mp4",prefix, hex.EncodeToString(randomBytes))

    // Upload video to Amazon S3
    _, err = cfg.s3Client.PutObject(
        r.Context(),
        &s3.PutObjectInput{
            Bucket:      aws.String(cfg.s3Bucket),
            Key:         aws.String(fileKey),
            Body:        processedFile,
            ContentType: aws.String(mimeMediaType),
        },
    )
    if err != nil {
        respondWithError(w, http.StatusInternalServerError, "Unable to upload video to S3", err)
        return
    }

    // Generate S3 video URL - actually tubely-private-9981,portrait/fileKey.mp4
    videoURL := fmt.Sprintf("%s,%s",cfg.s3Bucket, fileKey)

    // Update video metadata
    video.VideoURL = &videoURL

    err = cfg.db.UpdateVideo(video)
    if err != nil {
        respondWithError(w, http.StatusInternalServerError, "Couldn't update video", err)
        return
    }

    //Generate presigned URL
    signedVideo, err := cfg.dbVideoToSignedVideo(video)
    if err != nil {
        respondWithError(w, http.StatusInternalServerError, "Couldn't generate presigned URL", err)
        return
    }

    // Return updated video
    respondWithJSON(w, http.StatusOK, signedVideo)
}