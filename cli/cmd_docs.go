package cli

import (
	"github.com/spf13/cobra"
)

func (a *App) docsCmd() *cobra.Command {
	const defaultLimit = 50

	cmd := &cobra.Command{
		Use:   "docs",
		Short: "List FreeBSD books and articles",
		Long: `List all books and articles from the FreeBSD documentation portal.

Results include both books (handbooks, developer guides, etc.) and articles.
Use --limit to cap the number of results, --output to choose the format.`,
		Example: `  fbsd docs
  fbsd docs --limit 10
  fbsd docs --output json
  fbsd docs --fields title,type,url`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			n := a.effectiveLimit(defaultLimit)
			a.progressf("fetching FreeBSD documentation list...")
			docs, err := a.client.Docs(cmd.Context(), n)
			if err != nil {
				return mapFetchErr(err)
			}
			return a.renderOrEmpty(docs, len(docs))
		},
	}
	return cmd
}
