package ingest

import (
	"context"
	"log/slog"
	"time"

	"github.com/santaniello/athena/internal/application/oplog"
	domainknowledge "github.com/santaniello/athena/internal/domain/knowledge"
	domainllm "github.com/santaniello/athena/internal/domain/llm"
	"github.com/santaniello/athena/internal/domain/web"
)

// Transactor runs fn inside a single atomic unit of work, so the chunk/
// item/ingested-file replace in ImportFile either all lands or none of
// it does. Defined here (consumer side) per Go convention; implemented by
// internal/infrastructure/sqlite.SQLTransactor.
type Transactor interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// IndexGuard reports whether a knowledge mutation may proceed right now, and
// reserves the index against a concurrent reload for as long as one is in
// flight. Defined here (consumer side) per Go convention; implemented by
// *applicationknowledge.IndexLoader.
//
// CheckMutationAllowed is a point-in-time read. ImportFile instead holds
// BeginMutation/EndMutation for its entire operation — a point-in-time
// check alone would let a retry started mid-import interleave its
// ListCurrent/ReplaceAll with the file's transaction commit and
// VectorStore reconciliation.
type IndexGuard interface {
	CheckMutationAllowed() error
	BeginMutation() error
	EndMutation()
}

// Service implements the notes-import pipeline against the application's
// ports.
type Service struct {
	chunks        domainknowledge.ChunkRepository
	ingestedFiles domainknowledge.IngestedFileRepository
	items         domainknowledge.Repository
	documents     domainknowledge.DocumentRepository
	llm           domainllm.Provider
	tx            Transactor
	store         domainknowledge.VectorStore
	index         IndexGuard
	fetcher       web.Fetcher
	// models reports the embedding model currently in effect; nil means the
	// built-in default (tests build a Service literal without it).
	models domainllm.EmbeddingModelSource
	logger *slog.Logger
}

// Option customizes a Service at construction.
type Option func(*Service)

// WithModelResolver makes the service follow the user's embedding model
// choice instead of the built-in default.
func WithModelResolver(models domainllm.EmbeddingModelSource) Option {
	return func(s *Service) { s.models = models }
}

// WithLogger injects the module-scoped logger. Without it the service logs nothing.
func WithLogger(logger *slog.Logger) Option {
	return func(s *Service) { s.logger = logger }
}

// events returns the service logger, never nil.
func (s *Service) events() *slog.Logger { return oplog.Safe(s.logger) }

// embeddingModel returns the embedding model currently in effect.
func (s *Service) embeddingModel() string {
	if s.models == nil {
		return domainllm.EmbeddingModel
	}
	return s.models.EmbeddingModel()
}

// NewService creates a notes-import Service.
func NewService(
	chunks domainknowledge.ChunkRepository,
	ingestedFiles domainknowledge.IngestedFileRepository,
	items domainknowledge.Repository,
	documents domainknowledge.DocumentRepository,
	llm domainllm.Provider,
	tx Transactor,
	store domainknowledge.VectorStore,
	index IndexGuard,
	fetcher web.Fetcher,
	opts ...Option,
) *Service {
	service := &Service{
		chunks: chunks, ingestedFiles: ingestedFiles, items: items, documents: documents, llm: llm, tx: tx,
		store: store, index: index, fetcher: fetcher,
	}
	for _, opt := range opts {
		opt(service)
	}
	return service
}

// IndexingWarning wraps a post-commit VectorStore reconciliation failure —
// ImportFile's Remove(old chunk IDs)/Add(new chunks) calls after its
// SQLite transaction has already committed. The durable import is never
// rolled back for this; ImportFile reports it as an ingest.FileFailure
// under Summary.IndexWarnings rather than Summary.Failures, since
// ingested_files now legitimately records the new mtime/model and a
// repeated import would correctly skip the file.
type IndexingWarning struct {
	// Err is the underlying VectorStore error (Add/Remove).
	Err error
}

func (w *IndexingWarning) Error() string {
	return "knowledge index reconciliation failed: " + w.Err.Error()
}

func (w *IndexingWarning) Unwrap() error {
	return w.Err
}

// reconcileContext returns a short-lived context for post-commit VectorStore
// reconciliation (Add/Remove), independent of the original request context.
// It is deliberately not the caller's ctx: a request context canceled right
// after commit must not skip mandatory in-memory cleanup and leave stale
// content searchable.
func reconcileContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}
