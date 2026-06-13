package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func (a *App) searchCmd() *cobra.Command {
	const defaultLimit = 20

	cmd := &cobra.Command{
		Use:   "search <query>",
		Short: "Search FreeBSD docs by title or description",
		Long: `Search across all FreeBSD documentation titles and descriptions.

The search is case-insensitive and matches substrings. Results include books
and articles that contain the query in their title or description.`,
		Example: `  fbsd search handbook
  fbsd search "virtual memory"
  fbsd search networking --limit 5
  fbsd search ports --output json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			query := args[0]
			n := a.effectiveLimit(defaultLimit)
			a.progressf("searching FreeBSD docs for %q...", query)
			results, err := a.client.Search(cmd.Context(), query, n)
			if err != nil {
				return mapFetchErr(err)
			}
			if len(results) == 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "no results for %q\n", query)
				return codeError(exitNoData, nil)
			}
			return a.renderOrEmpty(results, len(results))
		},
	}
	return cmd
}
