package s3

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/modules/regulation/domain"
	"github.com/ISIT-coursework/IntelligentDelayForecasting/core/golang/internal/platform/config"
)

type Store struct {
	Client *minio.Client
	Bucket string
}

func New(c config.Config) (Store, error) {
	client, e := minio.New(c.String("s3.endpoint"), &minio.Options{Creds: credentials.NewStaticV4(c.String("s3.access_key"), c.String("s3.secret_key"), ""), Secure: c.Bool("s3.use_ssl")})
	return Store{client, c.String("s3.bucket_regulations")}, e
}

func (s Store) Check(ctx context.Context) error {
	yes, e := s.Client.BucketExists(ctx, s.Bucket)
	if e != nil {
		return e
	}
	if !yes {
		return domain.Storage
	}
	return nil
}

func (s Store) Put(ctx context.Context, v domain.Version, b []byte) error {
	info, e := s.Client.PutObject(ctx, s.Bucket, v.Key, bytes.NewReader(b), v.Size, minio.PutObjectOptions{ContentType: v.Media, UserMetadata: map[string]string{"sha256": v.SHA, "document-id": v.Doc, "version-id": v.ID}})
	if e != nil {
		return e
	}
	if info.Size != v.Size || info.ETag == "" {
		return errors.New("не удалось подтвердить загрузку")
	}
	return nil
}

func (s Store) Get(ctx context.Context, v domain.Version) ([]byte, error) {
	obj, e := s.Client.GetObject(ctx, s.Bucket, v.Key, minio.GetObjectOptions{})
	if e != nil {
		return nil, e
	}
	defer func() { _ = obj.Close() }()
	b, e := io.ReadAll(io.LimitReader(obj, v.Size+1))
	if e != nil || int64(len(b)) != v.Size {
		return nil, domain.Storage
	}
	return b, nil
}

func (s Store) Orphans(ctx context.Context, before time.Time, referenced func(context.Context, string) (bool, error)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	for obj := range s.Client.ListObjects(ctx, s.Bucket, minio.ListObjectsOptions{Prefix: "regulations/", Recursive: true}) {
		if obj.Err != nil {
			return obj.Err
		}
		if !obj.LastModified.Before(before) || strings.Count(obj.Key, "/") != 3 {
			continue
		}
		ok, e := referenced(ctx, obj.Key)
		if e != nil {
			return e
		}
		if !ok {
			if e = s.Client.RemoveObject(ctx, s.Bucket, obj.Key, minio.RemoveObjectOptions{}); e != nil {
				return e
			}
		}
	}
	return nil
}
