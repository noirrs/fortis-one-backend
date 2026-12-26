package logging

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/noirrs/fortis-one-backend/internal/core/security/crypto"
	"github.com/noirrs/fortis-one-backend/internal/core/security/crypto/keys"
	types "github.com/noirrs/fortis-one-backend/internal/shared/types/logging"
	"go.mongodb.org/mongo-driver/mongo"
)

// ANSI color codes
const (
	colorReset   = "\033[0m"
	colorGray    = "\033[90m"
	colorCyan    = "\033[36m"
	colorGreen   = "\033[32m"
	colorYellow  = "\033[33m"
	colorRed     = "\033[31m"
	colorMagenta = "\033[35m"
	colorWhite   = "\033[97m"
	colorBlue    = "\033[94m"
	bgRed        = "\033[41m"
)

// Fixed column widths
const (
	timestampWidth  = 19 // "2026-01-11 17:10:57"
	levelWidth      = 5  // "DEBUG" is longest
	componentWidth  = 12 // fixed component width
	maxMessageWidth = 60 // max width before wrapping
)

// Sink represents a logging sink that can receive log messages.

// 2 different: one sync file sink, one async mongodb sink

type Sink struct {
	Collection   string
	KeyManager   *keys.KeyManager
	SinkCrypto   *crypto.SinkCrypto
	MongoSink    *MongoSink
	TerminalSink *TerminalSink
}

type SinkConfig struct {
	//	FolderPath  string
	Collection     string
	EnableTerminal bool
	// TTLMinutes  int64
	// MaxFileSize int64 // in bytes
}

type FileSinkConfig struct {
	maxSize     int64
	currentSize int64
	lastRotate  time.Time
}

type FileSink struct {
	folderPath string
	file       io.WriteCloser
	config     FileSinkConfig
	ttlMinutes int64
	mu         sync.Mutex
}

type MongoSink struct {
	collection *mongo.Collection
	logChannel chan *crypto.EncryptedPayload // buffered channel for async logging means we don't block main flow on logging operations
	quitChan   chan struct{}
}

type TerminalSink struct {
	writer io.Writer
	mu     sync.Mutex
}

func NewSinkManager(config SinkConfig, database mongo.Database, keyManager *keys.KeyManager) (Sink, error) {
	// create sink for both types
	//NewFileSink(config.FolderPath, config.MaxFileSize, config.TTLMinutes)
	mongoSink, err := NewMongoSink(database, config.Collection)
	if err != nil {
		return Sink{}, err
	}

	var terminalSink *TerminalSink
	if config.EnableTerminal {
		terminalSink = NewTerminalSink(os.Stdout)
	}

	return Sink{
		Collection:   config.Collection,
		KeyManager:   keyManager,
		SinkCrypto:   crypto.NewSinkCrypto(keyManager),
		MongoSink:    mongoSink,
		TerminalSink: terminalSink,
	}, nil
}

func NewMongoSink(database mongo.Database, collectionName string) (*MongoSink, error) {
	collection := database.Collection(collectionName)

	sink := &MongoSink{
		collection: collection,
		logChannel: make(chan *crypto.EncryptedPayload, 100), // buffered channel with capacity of 100
		quitChan:   make(chan struct{}),
	}

	go sink.startAsyncLogging()

	return sink, nil
}

func (ms *MongoSink) startAsyncLogging() {
	for {
		select {
		case encryptedPayload := <-ms.logChannel:
			// Insert encrypted log entry into MongoDB
			_, err := ms.collection.InsertOne(context.Background(), encryptedPayload)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Failed to insert encrypted log entry: %v\n", err)
			}
		case <-ms.quitChan:
			return
		}
	}
}

func (ms *Sink) Write(entry types.LogEntry) error {
	// Write to terminal sink (unencrypted, pretty)
	if ms.TerminalSink != nil {
		ms.TerminalSink.Write(entry)
	}

	// Write to mongo sink (encrypted)
	encryptedEntry, err := ms.SinkCrypto.EncryptForSink(entry)
	if err != nil {
		return err
	}

	ms.MongoSink.logChannel <- encryptedEntry
	return nil
}

func (ms *MongoSink) Close() error {
	close(ms.quitChan)
	return nil
}

// TerminalSink implementation

func NewTerminalSink(writer io.Writer) *TerminalSink {
	return &TerminalSink{
		writer: writer,
	}
}

func (ts *TerminalSink) Write(entry types.LogEntry) error {
	ts.mu.Lock()
	defer ts.mu.Unlock()

	// Format timestamp
	timestamp := entry.Timestamp.Format("2006-01-02 15:04:05")

	// Format level with color
	levelStr := padRight(entry.Level.String(), levelWidth)
	coloredLevel := ts.colorizeLevel(entry.Level, levelStr)

	// Format component (fixed width, cyan)
	component := padRight(fmt.Sprintf("[%s]", entry.Component), componentWidth)
	coloredComponent := fmt.Sprintf("%s%s%s", colorCyan, component, colorReset)

	// Gray separator
	sep := fmt.Sprintf("%s│%s", colorGray, colorReset)

	// Build message and wrap if needed
	message := string(entry.Message)
	messageLines := wrapText(message, maxMessageWidth)

	// First line
	line := fmt.Sprintf("%s %s %s %s %s %s %s\n",
		timestamp,
		sep,
		coloredLevel,
		sep,
		coloredComponent,
		sep,
		messageLines[0],
	)
	ts.writer.Write([]byte(line))

	// Continuation lines for wrapped message
	if len(messageLines) > 1 {
		ts.writeContinuationLines(messageLines[1:])
	}

	// Fields on next line(s) if present
	if len(entry.Fields) > 0 {
		ts.writeFields(entry.Fields)
	}

	return nil
}

func (ts *TerminalSink) writeFields(fields map[string]any) {
	// Build padding for continuation lines
	padding := strings.Repeat(" ", timestampWidth)
	sep := fmt.Sprintf("%s│%s", colorGray, colorReset)
	levelPad := strings.Repeat(" ", levelWidth)
	componentPad := strings.Repeat(" ", componentWidth)

	// Build fields string
	var fieldParts []string
	for k, v := range fields {
		fieldParts = append(fieldParts, fmt.Sprintf("%s=%v", k, v))
	}
	fieldsStr := strings.Join(fieldParts, " ")

	// Write continuation line with fields
	line := fmt.Sprintf("%s %s %s %s %s %s   %s\n",
		padding,
		sep,
		levelPad,
		sep,
		componentPad,
		sep,
		fieldsStr,
	)

	ts.writer.Write([]byte(line))
}

func (ts *TerminalSink) colorizeLevel(level types.LogLevel, text string) string {
	var color string
	switch level {
	case types.Debug:
		color = colorGray
	case types.Info:
		color = colorMagenta
	case types.Success:
		color = colorGreen
	case types.Warn:
		color = colorYellow
	case types.Error:
		color = colorRed
	case types.Security:
		color = colorBlue
	case types.Fatal:
		color = bgRed + colorWhite
	default:
		color = colorReset
	}
	return fmt.Sprintf("%s%s%s", color, text, colorReset)
}

func (ts *TerminalSink) Close() error {
	return nil
}

// writeContinuationLines writes wrapped message lines with proper alignment
func (ts *TerminalSink) writeContinuationLines(lines []string) {
	padding := strings.Repeat(" ", timestampWidth)
	sep := fmt.Sprintf("%s│%s", colorGray, colorReset)
	levelPad := strings.Repeat(" ", levelWidth)
	componentPad := strings.Repeat(" ", componentWidth)

	for _, line := range lines {
		continuationLine := fmt.Sprintf("%s %s %s %s %s %s %s\n",
			padding,
			sep,
			levelPad,
			sep,
			componentPad,
			sep,
			line,
		)
		ts.writer.Write([]byte(continuationLine))
	}
}

// Helper function to pad string to fixed width
func padRight(s string, width int) string {
	if len(s) >= width {
		return s[:width]
	}
	return s + strings.Repeat(" ", width-len(s))
}

// wrapText wraps text to the specified width, breaking on word boundaries
func wrapText(text string, width int) []string {
	if len(text) <= width {
		return []string{text}
	}

	var lines []string
	words := strings.Fields(text)
	currentLine := ""

	for _, word := range words {
		if currentLine == "" {
			currentLine = word
		} else if len(currentLine)+1+len(word) <= width {
			currentLine += " " + word
		} else {
			lines = append(lines, currentLine)
			currentLine = word
		}
	}

	if currentLine != "" {
		lines = append(lines, currentLine)
	}

	if len(lines) == 0 {
		return []string{text}
	}

	return lines
}
