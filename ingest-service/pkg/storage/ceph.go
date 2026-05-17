package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type CephClient struct {
	client     *s3.Client
	bucketName string
}

func NewCephClient(endpoint, accessKey, secretKey, bucketName string) (*CephClient, error) {
	cfg, err := config.LoadDefaultConfig(context.TODO(),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(accessKey, secretKey, "")),
		config.WithRegion("us-east-1"),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to load config: %w", err)
	}

	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(endpoint)
		o.UsePathStyle = true
	})

	return &CephClient{
		client:     client,
		bucketName: bucketName,
	}, nil
}

func (c *CephClient) UploadChunk(ctx context.Context, taskID, filename string, chunkNumber int64, data []byte) error {
	key := fmt.Sprintf("%s/%s_part_%d", taskID, filename, chunkNumber)
	
	_, err := c.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(c.bucketName),
		Key:    aws.String(key),
		Body:   bytes.NewReader(data),
	})
	if err != nil {
		return fmt.Errorf("failed to upload chunk: %w", err)
	}
	return nil
}

func (c *CephClient) MergeChunks(ctx context.Context, taskID, filename string, totalChunks int64) (string, error) {
	var buffer bytes.Buffer

	for i := int64(0); i < totalChunks; i++ {
		key := fmt.Sprintf("%s/%s_part_%d", taskID, filename, i)
		
		result, err := c.client.GetObject(ctx, &s3.GetObjectInput{
			Bucket: aws.String(c.bucketName),
			Key:    aws.String(key),
		})
		if err != nil {
			return "", fmt.Errorf("failed to get chunk %d: %w", i, err)
		}

		_, err = io.Copy(&buffer, result.Body)
		result.Body.Close()
		if err != nil {
			return "", fmt.Errorf("failed to read chunk %d: %w", i, err)
		}
	}

	finalKey := fmt.Sprintf("%s/%s", taskID, filename)
	_, err := c.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(c.bucketName),
		Key:    aws.String(finalKey),
		Body:   bytes.NewReader(buffer.Bytes()),
	})
	if err != nil {
		return "", fmt.Errorf("failed to upload merged file: %w", err)
	}

	for i := int64(0); i < totalChunks; i++ {
		key := fmt.Sprintf("%s/%s_part_%d", taskID, filename, i)
		c.client.DeleteObject(ctx, &s3.DeleteObjectInput{
			Bucket: aws.String(c.bucketName),
			Key:    aws.String(key),
		})
	}

	return finalKey, nil
}

func (c *CephClient) DownloadFile(ctx context.Context, filePath string) (io.ReadCloser, error) {
	result, err := c.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(c.bucketName),
		Key:    aws.String(filePath),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to download file: %w", err)
	}
	return result.Body, nil
}
