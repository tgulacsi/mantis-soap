// Copyright 2017, 2026 Tamás Gulácsi. All rights reserved.
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package mantiscmd

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/UNO-SOFT/cli"
	"github.com/UNO-SOFT/zlog/v2"
	"github.com/google/renameio/v2"
	"github.com/tgulacsi/mantis-soap"
	"github.com/titanous/json5"
	"github.com/zRedShift/mimemagic"
)

// App returns an *ff.Command usable as app.
func App(cl *mantis.Client) *cli.Command {
	existCmd := &cli.Command{Name: "exist", Usage: "check the existence of issues",
		Exec: func(ctx context.Context, state *cli.State) error {
			args := state.Args
			issueIDs, err := toInts(args)
			if err != nil {
				return err
			}
			answer := make(map[string]any, len(issueIDs))
			for _, i := range issueIDs {
				exists, err := cl.IssueExists(ctx, i)
				if err != nil {
					return err
				}
				answer[strconv.Itoa(i)] = exists
			}
			return E(answer)
		},
	}
	getIssuesCmd := &cli.Command{Name: "get", Usage: "get",
		Exec: func(ctx context.Context, state *cli.State) error {
			args := state.Args
			issueIDs, err := toInts(args)
			if err != nil {
				return err
			}
			answer := make(map[string]any, len(issueIDs))
			for _, i := range issueIDs {
				issue, err := cl.IssueGet(ctx, i)
				if err != nil {
					return err
				}
				answer[strconv.Itoa(i)] = issue
			}
			return E(answer)
		},
	}
	searchIssuesCmd := &cli.Command{Name: "search", Usage: "search",
		Exec: func(ctx context.Context, state *cli.State) error {
			args := state.Args
			var filter mantis.FilterSearchData
			if err := json5.Unmarshal([]byte(strings.Join(args, " ")), &filter); err != nil {
				return fmt.Errorf("unmarshal %q as %#v: %w", args, filter, err)
			}
			ids, err := cl.FilterSearchIssueIDs(ctx, filter, 0, 1000)
			if err != nil {
				return err
			}
			slices.Sort(ids)
			return E(ids)
		},
	}

	getMonitorsCmd := &cli.Command{Name: "monitors", Usage: "get monitors",
		Exec: func(ctx context.Context, state *cli.State) error {
			args := state.Args
			issueIDs, err := toInts(args)
			if err != nil {
				return err
			}
			answer := make(map[string]any, len(issueIDs))
			for _, i := range issueIDs {
				issue, err := cl.IssueGet(ctx, i)
				if err != nil {
					return err
				}
				answer[strconv.Itoa(i)] = issue.Monitors
			}
			return E(answer)
		},
	}

	addAttachmentCmd := &cli.Command{Name: "attach", Usage: "attach a file to the issue",
		Exec: func(ctx context.Context, state *cli.State) error {
			args := state.Args
			issueID, err := strconv.Atoi(args[0])
			if err != nil {
				return err
			}
			fn := args[1]

			issue, err := cl.IssueGet(ctx, issueID)
			if err != nil {
				return err
			}
			logger := zlog.SFromContext(ctx)
			for _, at := range issue.Attachments {
				if at.FileName == fn && at.Size > 0 {
					logger.Info("Attachment already there.", "file", fn)
					return nil
				}
			}
			fh, err := os.Open(fn)
			if err != nil {
				return err
			}
			defer fh.Close()

			t, err := mimemagic.MatchFile(fh)
			if err != nil {
				return err
			}
			if _, err = fh.Seek(0, 0); err != nil {
				return err
			}
			if _, err := cl.IssueAttachmentAdd(ctx, issueID, filepath.Base(fn), t.MediaType(), fh); err != nil {
				return fmt.Errorf("add attachment %q: %w", fn, err)
			}
			return nil
		},
	}

	issueListAttachmentsCmd := &cli.Command{Name: "attachments",
		Usage: "list attachments",
		Exec: func(ctx context.Context, state *cli.State) error {
			args := state.Args
			issueID, err := strconv.Atoi(args[0])
			if err != nil {
				return err
			}
			issue, err := cl.IssueGet(ctx, issueID)
			if err != nil {
				return err
			}

			return E(issue.Attachments)
		},
	}

	flags := flag.NewFlagSet("download-attachment", flag.ContinueOnError)
	flagDownloadPath := flags.String("output", "", "output directory/file")
	issueDownloadAttachmentCmd := &cli.Command{Name: "download",
		Flags:       flags,
		FlagConfigs: []cli.FlagConfig{{Name: "output", Short: "o"}},
		Usage:       "download attachments of the issue",
		Exec: func(ctx context.Context, state *cli.State) error {
			args := state.Args
			issueID, err := strconv.Atoi(args[0])
			if err != nil {
				return err
			}
			issue, err := cl.IssueGet(ctx, issueID)
			if err != nil {
				return fmt.Errorf("first id must be an issueID, got %v: %w", issueID, err)
			}
			var only map[int]struct{}
			if len(args) > 1 { // first is issue, all others the attachments
				only = make(map[int]struct{}, len(args)-1)
				for _, a := range args[1:] {
					i, err := strconv.Atoi(a)
					if err != nil {
						return fmt.Errorf("%s: %w", a, err)
					}
					only[i] = struct{}{}
				}
			}

			if *flagDownloadPath != "" {
				os.MkdirAll(*flagDownloadPath, 0775)
			}
			for _, att := range issue.Attachments {
				if only != nil {
					if _, ok := only[att.ID]; !ok {
						continue
					}
				}

				r, err := cl.IssueAttachmentGet(ctx, att.ID)
				if err != nil {
					return err
				}
				if *flagDownloadPath == "" {
					_, err = io.Copy(os.Stdout, r)
					return err
				}

				fh, err := renameio.NewPendingFile(filepath.Join(*flagDownloadPath, att.FileName))
				if err != nil {
					return err
				}
				if _, err = io.Copy(fh, r); err != nil {
					fh.Close()
					return err
				}
				if err = fh.CloseAtomicallyReplace(); err != nil {
					return err
				}
			}

			return nil
		},
	}

	attachmentCmd := cli.Command{Name: "attachment", Summary: "do sth with attachments",
		Exec: issueListAttachmentsCmd.Exec,
		SubCommands: []*cli.Command{
			copyCommand(addAttachmentCmd, "add"),
			copyCommand(issueListAttachmentsCmd, "list"),
			copyCommand(issueDownloadAttachmentCmd, "download"),
		},
	}

	addMonitorsCmd := &cli.Command{Name: "add", Usage: "add monitor",
		Exec: func(ctx context.Context, state *cli.State) error {
			args := state.Args
			issueID, err := strconv.Atoi(args[0])
			if err != nil {
				return err
			}
			return addMonitors(ctx, cl, issueID, args[1:])
		},
	}
	statusCmd := cli.Command{Name: "status",
		Summary: "set issue's status",
		Usage:   "<status> <issueID> [issueID...]",
		Exec: func(ctx context.Context, state *cli.State) error {
			args := state.Args
			status, err := strconv.Atoi(args[0])
			if err != nil {
				return err
			}
			issueIDs, err := toInts(args[1:])
			if err != nil {
				return err
			}
			for _, issueID := range issueIDs {
				issue, err := cl.IssueGet(ctx, issueID)
				if err != nil {
					return err
				}
				if issue.Status.ID >= status {
					fmt.Printf("SKIP %d (%d=%q)\n", issueID, issue.Status.ID, issue.Status.Name)
					continue
				}
				issue.Status.ID, issue.Status.Name = status, ""
				custFields := make([]mantis.CustomFieldData, 0, len(issue.CustomFields))
				for _, f := range issue.CustomFields {
					if f.Value != "" {
						custFields = append(custFields, f)
					}
				}
				issue.CustomFields = custFields
				if _, err = cl.IssueUpdate(ctx, issueID, issue); err != nil {
					return err
				}
			}
			return nil
		},
	}

	issueCmd := &cli.Command{Name: "issue", Usage: "do sth on issues",
		SubCommands: []*cli.Command{
			existCmd, getIssuesCmd, searchIssuesCmd,
			getMonitorsCmd, addMonitorsCmd,
			addAttachmentCmd, issueListAttachmentsCmd, issueDownloadAttachmentCmd,
			&statusCmd,
		},
	}

	flags = flag.NewFlagSet("add-note", flag.ContinueOnError)
	flagAddNotePrivate := flags.Bool("private", false, "private")
	addNoteCmd := &cli.Command{
		Name: "add", Flags: flags,
		Usage: "add a note to an issue",
		Exec: func(ctx context.Context, state *cli.State) error {
			args := state.Args
			issueID, err := strconv.Atoi(args[0])
			if err != nil {
				return err
			}
			args = args[1:]
			note := strings.TrimSpace(strings.Join(args, " "))
			if note == "" {
				b, err := io.ReadAll(os.Stdin)
				if err != nil {
					return err
				}
				note = string(b)
			}
			var vs *mantis.ObjectRef
			if *flagAddNotePrivate {
				vs = &mantis.ObjectRef{ID: 50}
			}
			noteID, err := cl.IssueNoteAdd(ctx, issueID, mantis.IssueNoteData{
				Reporter:  cl.User,
				Text:      note,
				ViewState: vs,
			})
			if err != nil {
				return err
			}
			logger := zlog.SFromContext(ctx)
			logger.Info("added", "note", noteID)
			return nil
		},
	}
	noteCmd := &cli.Command{Name: "note", Usage: "do sth with notes",
		SubCommands: []*cli.Command{addNoteCmd},
	}

	listProjectsCmd := &cli.Command{Name: "list", Usage: "list projects",
		Exec: func(ctx context.Context, state *cli.State) error {
			args := state.Args
			projects, err := cl.ProjectsGetUserAccessible(ctx)
			if err != nil {
				return err
			}
			if len(args) != 0 {
				m := make(map[string]int, len(projects))
				for i := range projects {
					m[projects[i].Name] = i
				}
				pp := make([]mantis.ProjectData, 0, len(args))
				for _, a := range args {
					if i, found := m[a]; !found {
						return fmt.Errorf("%q not found", a)
					} else {
						pp = append(pp, projects[i])
					}
				}
				projects = pp
			}
			return E(projects)
		},
	}

	var projectID int
	pVersionsListCmd := &cli.Command{Name: "list", Usage: "list project versions <projectID>",
		Exec: func(ctx context.Context, state *cli.State) error {
			versions, err := cl.ProjectVersionsList(ctx, projectID)
			enc := jsontext.NewEncoder(os.Stdout)
			for _, v := range versions {
				if encErr := json.MarshalEncode(enc, v); encErr != nil && err == nil {
					err = encErr
				}
			}
			return err
		},
	}

	flags = flag.NewFlagSet("project-version-add", flag.ContinueOnError)
	pVersionsAddDescription := flags.String("description", "", "version description")
	pVersionsAddReleased := flags.Bool("released", false, "released?")
	pVersionsAddObsolete := flags.Bool("obsolete", false, "obsolete?")
	pVersionsAddDate := flags.String("date", "", "date")
	pVersionsAddCmd := &cli.Command{Name: "add", Usage: "add project version", Flags: flags,
		Exec: func(ctx context.Context, state *cli.State) error {
			args := state.Args
			if len(args) == 0 {
				return fmt.Errorf("version name is required")
			}
			var date *mantis.Time
			if *pVersionsAddDate != "" {
				date = new(mantis.Time)
				if err := date.UnmarshalText([]byte(*pVersionsAddDate)); err != nil {
					return err
				}
			}
			id, err := cl.ProjectVersionAdd(ctx, projectID, args[0], *pVersionsAddDescription, *pVersionsAddReleased, *pVersionsAddObsolete, date)
			fmt.Println(id)
			return err
		},
	}

	flags = flag.NewFlagSet("project-version-update", flag.ContinueOnError)
	pVersionsUpdateDescription := flags.String("description", "", "version description")
	var versionsUpdateReleased, versionsUpdateObsolete TriBool
	flags.Var(&versionsUpdateReleased, "released", "released?")
	flags.Var(&versionsUpdateObsolete, "obsolete", "obsolete?")
	pVersionsUpdateDate := flags.String("date", "", "date")
	pVersionsUpdateCmd := &cli.Command{Name: "update",
		Usage: "update project version <versionID> [name]",
		Flags: flags,
		Exec: func(ctx context.Context, state *cli.State) error {
			args := state.Args
			if len(args) == 0 {
				return fmt.Errorf("versionID is required")
			}
			id, err := strconv.Atoi(args[0])
			if err != nil {
				return err
			}

			projects, err := cl.ProjectsGetUserAccessible(ctx)
			if err != nil {
				return err
			}
			var data mantis.ProjectVersionData
		OuterLoop:
			for _, p := range projects {
				versions, err := cl.ProjectVersionsList(ctx, p.ID)
				if err != nil {
					return err
				}
				for _, v := range versions {
					if v.ID == id {
						data = v
						break OuterLoop
					}
				}
			}
			if data.ID != id {
				return fmt.Errorf("versionID %d not found", id)
			}

			var date *mantis.Time
			if *pVersionsUpdateDate != "" {
				date = new(mantis.Time)
				if err := date.UnmarshalText([]byte(*pVersionsUpdateDate)); err != nil {
					return err
				}
			}
			var name string
			if len(args) > 1 {
				name = args[1]
			}
			data.ProjectID, data.ID = projectID, id
			if name != "" {
				data.Name = name
			}
			if *pVersionsUpdateDescription != "" {
				data.Description = *pVersionsUpdateDescription
			}
			if !date.IsZero() {
				data.DateOrder = date
			}
			if versionsUpdateReleased.IsSet() {
				data.Released = versionsUpdateReleased.Bool()
			}
			if versionsUpdateObsolete.IsSet() {
				data.Obsolete = versionsUpdateObsolete.Bool()
			}
			logger := zlog.SFromContext(ctx)
			logger.Debug("ProjectVersionUpdate", "data", data)
			return cl.ProjectVersionUpdate(ctx, data)
		},
	}

	pVersionsDeleteCmd := &cli.Command{Name: "delete",
		Usage: "delete project version <versionID>",
		Exec: func(ctx context.Context, state *cli.State) error {
			args := state.Args
			if len(args) == 0 {
				return fmt.Errorf("versionID is required")
			}
			versionID, err := strconv.Atoi(args[0])
			if err != nil {
				return err
			}
			return cl.ProjectVersionDelete(ctx, versionID)
		},
	}

	flags = flag.NewFlagSet("projects", flag.ContinueOnError)
	flags.IntVar(&projectID, "project", 0, "project id")
	projectVersionsCmd := &cli.Command{Name: "versions", Usage: "do sth with versions",
		Flags:       flags,
		SubCommands: []*cli.Command{pVersionsListCmd, pVersionsAddCmd, pVersionsDeleteCmd, pVersionsUpdateCmd},
	}

	projectsCmd := &cli.Command{Name: "project", Usage: "do sth with projects",
		SubCommands: []*cli.Command{listProjectsCmd, projectVersionsCmd},
	}

	flags = flag.NewFlagSet("project-list-users", flag.ContinueOnError)
	usersAccessLevel := flags.Int("access-level", 10, "access level threshold")
	listUsersCmd := &cli.Command{Name: "list", Flags: flags,
		Summary: "user list [projectID]",
		Exec: func(ctx context.Context, state *cli.State) error {
			args := state.Args
			projectID := 1
			if len(args) != 0 {
				var err error
				if projectID, err = strconv.Atoi(args[0]); err != nil {
					return err
				}
			}
			users, err := cl.ProjectGetUsers(ctx, projectID, *usersAccessLevel)
			if err != nil {
				return err
			}
			return E(users)
		},
	}
	deleteAPITokenCmd := cli.Command{Name: "delete",
		Usage:   "delete <tokenName>",
		Summary: "delete token",
		Exec: func(ctx context.Context, state *cli.State) error {
			args := state.Args
			return cl.DeleteAPIToken(ctx, args[0])
		},
	}
	createAPITokenCmd := cli.Command{Name: "token",
		Usage:       "token [tokenName]",
		Summary:     "create a new API token with the given name",
		SubCommands: []*cli.Command{&deleteAPITokenCmd},
		Exec: func(ctx context.Context, state *cli.State) error {
			args := state.Args
			var name string
			if len(args) != 0 {
				name = args[0]
			}
			token, err := cl.CreateAPIToken(ctx, name)
			fmt.Println(token)
			return err
		},
	}
	usersCmd := &cli.Command{Name: "user", Usage: "do sth with users",
		SubCommands: []*cli.Command{listUsersCmd, &createAPITokenCmd},
	}

	flags = flag.NewFlagSet("mantiscli", flag.ContinueOnError)
	return &cli.Command{Name: "mantiscli", Flags: flags,
		Usage: "Mantis Command-Line Interface",
		SubCommands: []*cli.Command{
			&attachmentCmd,
			issueCmd, noteCmd, projectsCmd, usersCmd,
		},
	}
}

// E encodes the answer as JSON.
func E(answer any) error {
	if err := json.MarshalWrite(os.Stdout, answer, jsontext.WithIndent("  ")); err != nil {
		return fmt.Errorf("encoding answer: %w", err)
	}
	return nil
}

func toInts(args []string) ([]int, error) {
	var firstErr error
	ints := make([]int, 0, len(args))
	for _, a := range args {
		i, err := strconv.Atoi(a)
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("%q: %w", a, err)
			}
			continue
		}
		ints = append(ints, i)
	}
	return ints, firstErr
}
func addMonitors(ctx context.Context, cl *mantis.Client, issueID int, plusMonitors []string) error {
	issue, err := cl.IssueGet(ctx, issueID)
	if err != nil {
		return err
	}
	exists := make(map[string]struct{}, len(issue.Monitors)+len(plusMonitors))

	users, err := cl.ProjectGetUsers(ctx, 1, 0)
	if err != nil {
		return err
	}
	uM := make(map[string]mantis.AccountData, len(users))
	for _, u := range users {
		uM[u.Name] = u
	}

	for _, m := range issue.Monitors {
		exists[m.Name] = struct{}{}
	}
	var n int
	for _, p := range plusMonitors {
		if _, ok := exists[p]; ok {
			continue
		}
		u, ok := uM[p]
		if !ok {
			logger := zlog.SFromContext(ctx)
			logger.Info("unknown user", "plusMonitor", p)
			continue
		}
		issue.Monitors = append(issue.Monitors, u)
		exists[p] = struct{}{}
		n++
	}
	if encErr := E(issue.Monitors); encErr != nil && err == nil {
		err = encErr
	}

	if n == 0 || err != nil {
		return err
	}
	issue.CustomFields, issue.Attachments, issue.Notes = nil, nil, nil
	_, err = cl.IssueUpdate(ctx, issueID, issue)
	return err
}

type TriBool struct {
	isSet, value bool
}

func (tb *TriBool) IsBoolFlag() bool { return true }
func (tb *TriBool) String() string {
	if tb == nil || !tb.isSet {
		return ""
	} else if tb.value {
		return "true "
	}
	return "false"
}
func (tb *TriBool) Set(s string) error {
	var err error
	if tb.value, err = strconv.ParseBool(s); err != nil {
		return err
	}
	tb.isSet = true
	return nil
}
func (tb *TriBool) IsSet() bool { return tb != nil && tb.isSet }
func (tb *TriBool) Bool() bool  { return tb != nil && tb.value }

func copyCommand(cmd *cli.Command, name string) *cli.Command {
	cmd2 := *cmd
	cmd2.Name = name
	return &cmd2
}
