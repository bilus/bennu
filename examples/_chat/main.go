// Command chat serves an agentic chat: Gemini on Vertex AI answers with
// markdown-reading tools, BigQuery tools and <google-chart> custom elements.
package main

import (
	"cmp"
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"strings"

	"cloud.google.com/go/bigquery"
	"github.com/bilus/bennu"
	"google.golang.org/genai"
)

// theAgent serves every page; main sets it before the server starts.
var theAgent *agent

func main() {
	docs := flag.String("docs", ".", "directory whose markdown files the agent may read")
	project := flag.String("project", os.Getenv("GOOGLE_CLOUD_PROJECT"), "Google Cloud project for Vertex AI and BigQuery")
	region := flag.String("region", cmp.Or(os.Getenv("CLOUD_ML_REGION"), "global"), "Vertex AI region")
	model := flag.String("model", os.Getenv("CHAT_MODEL"), "Vertex AI model id; empty picks the first that works of "+strings.Join(candidateModels, ", "))
	flag.Parse()
	if *project == "" {
		log.Fatal("set -project or GOOGLE_CLOUD_PROJECT")
	}

	// os.Root keeps every open inside the directory, symlinks included;
	// mdFS then narrows it to markdown files.
	root, err := os.OpenRoot(*docs)
	if err != nil {
		log.Fatal(err)
	}
	// The list is read once, from the docs directory itself, not through
	// mdFS: the agent's file tools cannot read it, and need not.
	allowed, err := loadAllowList(root.FS(), allowedTablesFile)
	if err != nil {
		log.Fatalf("allowed tables: %v", err)
	}
	log.Printf("%d tables may be queried, from %s", len(allowed.names), allowedTablesFile)
	ctx := context.Background()
	// Both clients use Application Default Credentials.
	bq, err := bigquery.NewClient(ctx, *project)
	if err != nil {
		log.Fatal(err)
	}
	client, err := genai.NewClient(ctx, &genai.ClientConfig{Backend: genai.BackendVertexAI, Project: *project, Location: *region})
	if err != nil {
		log.Fatal(err)
	}
	// Fail at startup, not at the first question, when the model is missing.
	models := candidateModels
	if *model != "" {
		models = []string{*model}
	}
	picked, err := pickModel(ctx, client, models)
	if err != nil {
		log.Fatal(err)
	}
	theAgent = &agent{client: client, model: picked, docs: mdFS{root.FS()}, bq: bq, schemas: newCache[string, any](), project: *project, allowed: allowed}

	app := bennu.NewApp()
	mux := http.NewServeMux()
	mux.Handle(app.Handler("/chat", chatPageTree, mountChat))
	mux.Handle(app.Assets())
	mux.Handle(app.Socket())
	log.Printf("serving http://127.0.0.1:4003/chat (model %s, docs %s)", picked, *docs)
	log.Fatal(http.ListenAndServe("127.0.0.1:4003", mux))
}
