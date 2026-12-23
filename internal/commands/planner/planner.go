package planner

import (
	"fmt"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/output"
)

// PlannerCmd groups all Planner subcommands.
type PlannerCmd struct {
	Plans  PlansCmd         `cmd:"" help:"Planner plans"`
	Tasks  TasksCmd         `cmd:"" help:"Planner tasks"`
	Goals  GoalsCmd         `cmd:"" help:"Planner goals"`
	Groups PlannerGroupsCmd `cmd:"" help:"List your Microsoft 365 groups (plan owners)"`
}

// PlannerGroupsCmd lists the Microsoft 365 groups the user belongs to, which
// can own plans.
type PlannerGroupsCmd struct{}

func (c *PlannerGroupsCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(plannerService, "GetUserGroups", "list groups", map[string]any{})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

var plannerService = config.MustService("planner")

// titleChange builds the update of a plan, task, or goal: its title is the one
// field the CLI can change, and none of them can be without one.
func titleChange(idArg, id string, title commands.NonEmpty) (map[string]any, error) {
	return commands.Changes(map[string]any{idArg: id}, func(args map[string]any) {
		commands.SetNonEmpty(args, "title", title)
	}, "--title")
}

// --- Plans ---

// PlansCmd groups plan subcommands.
type PlansCmd struct {
	List   PlansListCmd   `cmd:"" help:"List plans"`
	Get    PlansGetCmd    `cmd:"" help:"Get a plan by ID"`
	Create PlansCreateCmd `cmd:"" help:"Create a plan"`
	Update PlansUpdateCmd `cmd:"" help:"Update a plan"`
}

type PlansListCmd struct {
	Max int `help:"Maximum number of results" default:"50"`
}

func (c *PlansListCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(plannerService, "QueryPlans", "list plans", map[string]any{})
	if err != nil {
		return err
	}
	return ctx.Output.PrintListFromData("plans", output.PlannerPlanColumns, data, c.Max)
}

type PlansGetCmd struct {
	ID string `arg:"" help:"Plan ID"`
}

func (c *PlansGetCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(plannerService, "GetPlan", "get plan", map[string]any{"planId": c.ID})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

type PlansCreateCmd struct {
	Title string `arg:"" help:"Plan title"`
}

func (c *PlansCreateCmd) Run(ctx *commands.Context) error {
	args := map[string]any{"title": c.Title}

	return ctx.Execute(commands.Operation{
		Service: plannerService,
		Tool:    "CreatePlan",
		Args:    args,
		Action:  "planner.create-plan",
		Summary: fmt.Sprintf("create plan %q", c.Title),
		Preview: map[string]any{"title": c.Title},
		Done:    "Plan created",
	})
}

type PlansUpdateCmd struct {
	ID    string            `arg:"" help:"Plan ID"`
	Title commands.NonEmpty `help:"New title" optional:""`
}

func (c *PlansUpdateCmd) Run(ctx *commands.Context) error {
	args, err := titleChange("planId", c.ID, c.Title)
	if err != nil {
		return err
	}

	return ctx.Execute(commands.Operation{
		Service: plannerService,
		Tool:    "UpdatePlan",
		Args:    args,
		Action:  "planner.update-plan",
		Summary: fmt.Sprintf("update plan %s", c.ID),
		Preview: map[string]any{"planId": c.ID},
		Done:    "Plan updated",
	})
}

// --- Tasks ---

type TasksCmd struct {
	List   TasksListCmd   `cmd:"" help:"List tasks in a plan"`
	Get    TasksGetCmd    `cmd:"" help:"Get a task by ID"`
	Create TasksCreateCmd `cmd:"" help:"Create a task"`
	Update TasksUpdateCmd `cmd:"" help:"Update a task"`
}

type TasksListCmd struct {
	PlanID string `arg:"" help:"Plan ID"`
	Max    int    `help:"Maximum number of results" default:"50"`
}

func (c *TasksListCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(plannerService, "QueryTasksInPlan", "list tasks", map[string]any{"planId": c.PlanID})
	if err != nil {
		return err
	}
	return ctx.Output.PrintListFromData("tasks", output.PlannerTaskColumns, data, c.Max)
}

type TasksGetCmd struct {
	ID string `arg:"" help:"Task ID"`
}

func (c *TasksGetCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(plannerService, "GetTask", "get task", map[string]any{"taskId": c.ID})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

type TasksCreateCmd struct {
	PlanID string `arg:"" help:"Plan ID"`
	Title  string `arg:"" help:"Task title"`
}

func (c *TasksCreateCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"planId": c.PlanID,
		"title":  c.Title,
	}

	return ctx.Execute(commands.Operation{
		Service: plannerService,
		Tool:    "CreateTask",
		Args:    args,
		Action:  "planner.create-task",
		Summary: fmt.Sprintf("create task %q in plan %s", c.Title, c.PlanID),
		Preview: map[string]any{"planId": c.PlanID, "title": c.Title},
		Done:    "Task created",
	})
}

type TasksUpdateCmd struct {
	ID    string            `arg:"" help:"Task ID"`
	Title commands.NonEmpty `help:"New title" optional:""`
}

func (c *TasksUpdateCmd) Run(ctx *commands.Context) error {
	args, err := titleChange("taskId", c.ID, c.Title)
	if err != nil {
		return err
	}

	return ctx.Execute(commands.Operation{
		Service: plannerService,
		Tool:    "UpdateTask",
		Args:    args,
		Action:  "planner.update-task",
		Summary: fmt.Sprintf("update task %s", c.ID),
		Preview: map[string]any{"taskId": c.ID},
		Done:    "Task updated",
	})
}

// --- Goals ---

type GoalsCmd struct {
	List   GoalsListCmd   `cmd:"" help:"List goals in a plan"`
	Get    GoalsGetCmd    `cmd:"" help:"Get a goal by ID"`
	Create GoalsCreateCmd `cmd:"" help:"Create a goal"`
	Update GoalsUpdateCmd `cmd:"" help:"Update a goal"`
}

type GoalsListCmd struct {
	PlanID string `arg:"" help:"Plan ID"`
}

func (c *GoalsListCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(plannerService, "QueryGoalsInPlan", "list goals", map[string]any{"planId": c.PlanID})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

type GoalsGetCmd struct {
	ID string `arg:"" help:"Goal ID"`
}

func (c *GoalsGetCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(plannerService, "GetGoal", "get goal", map[string]any{"goalId": c.ID})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

type GoalsCreateCmd struct {
	PlanID string `arg:"" help:"Plan ID"`
	Title  string `arg:"" help:"Goal title"`
}

func (c *GoalsCreateCmd) Run(ctx *commands.Context) error {
	args := map[string]any{
		"planId": c.PlanID,
		"title":  c.Title,
	}

	return ctx.Execute(commands.Operation{
		Service: plannerService,
		Tool:    "CreateGoal",
		Args:    args,
		Action:  "planner.create-goal",
		Summary: fmt.Sprintf("create goal %q in plan %s", c.Title, c.PlanID),
		Preview: map[string]any{"planId": c.PlanID, "title": c.Title},
		Done:    "Goal created",
	})
}

type GoalsUpdateCmd struct {
	ID    string            `arg:"" help:"Goal ID"`
	Title commands.NonEmpty `help:"New title" optional:""`
}

func (c *GoalsUpdateCmd) Run(ctx *commands.Context) error {
	args, err := titleChange("goalId", c.ID, c.Title)
	if err != nil {
		return err
	}

	return ctx.Execute(commands.Operation{
		Service: plannerService,
		Tool:    "UpdateGoal",
		Args:    args,
		Action:  "planner.update-goal",
		Summary: fmt.Sprintf("update goal %s", c.ID),
		Preview: map[string]any{"goalId": c.ID},
		Done:    "Goal updated",
	})
}
