package commands

// PlannerCmd groups all Planner subcommands.
type PlannerCmd struct {
	Plans  PlansCmd       `cmd:"" help:"Planner plans"`
	Tasks  TasksCmd       `cmd:"" help:"Planner tasks"`
	Goals  GoalsCmd       `cmd:"" help:"Planner goals"`
	Groups Tool[struct{}] `cmd:"" help:"List your Microsoft 365 groups (plan owners)" tool:"GetUserGroups" summary:"list groups"`
}

// PlansCmd groups plan subcommands.
type PlansCmd struct {
	List Tool[struct {
		Max int `help:"Maximum number of results" json:"-" default:"50"`
	}] `cmd:"" help:"List plans" tool:"QueryPlans" summary:"list plans" table:"plans"`
	Get Tool[struct {
		ID string `arg:"" help:"Plan ID" json:"planId"`
	}] `cmd:"" help:"Get a plan by ID" tool:"GetPlan" summary:"get plan"`
	Create Tool[struct {
		Title string `arg:"" help:"Plan title" json:"title" preview:"title"`
	}] `cmd:"" help:"Create a plan" tool:"CreatePlan" action:"planner.create-plan" summary:"create plan {title:q}" done:"Plan created"`
	Update Tool[struct {
		ID    string   `arg:"" help:"Plan ID" json:"planId" preview:"planId"`
		Title NonEmpty `help:"New title" json:"title,omitempty"`
	}] `cmd:"" help:"Update a plan" tool:"UpdatePlan" action:"planner.update-plan" summary:"update plan {planId}" update:"" done:"Plan updated"`
}

// TasksCmd groups task subcommands.
type TasksCmd struct {
	List Tool[struct {
		PlanID string `arg:"" help:"Plan ID" json:"planId"`
		Max    int    `help:"Maximum number of results" json:"-" default:"50"`
	}] `cmd:"" help:"List tasks in a plan" tool:"QueryTasksInPlan" summary:"list tasks" table:"tasks"`
	Get Tool[struct {
		ID string `arg:"" help:"Task ID" json:"taskId"`
	}] `cmd:"" help:"Get a task by ID" tool:"GetTask" summary:"get task"`
	Create Tool[struct {
		PlanID string `arg:"" help:"Plan ID" json:"planId" preview:"planId"`
		Title  string `arg:"" help:"Task title" json:"title" preview:"title"`
	}] `cmd:"" help:"Create a task" tool:"CreateTask" action:"planner.create-task" summary:"create task {title:q} in plan {planId}" done:"Task created"`
	Update Tool[struct {
		ID    string   `arg:"" help:"Task ID" json:"taskId" preview:"taskId"`
		Title NonEmpty `help:"New title" json:"title,omitempty"`
	}] `cmd:"" help:"Update a task" tool:"UpdateTask" action:"planner.update-task" summary:"update task {taskId}" update:"" done:"Task updated"`
}

// GoalsCmd groups goal subcommands.
type GoalsCmd struct {
	List Tool[struct {
		PlanID string `arg:"" help:"Plan ID" json:"planId"`
	}] `cmd:"" help:"List goals in a plan" tool:"QueryGoalsInPlan" summary:"list goals"`
	Get Tool[struct {
		ID string `arg:"" help:"Goal ID" json:"goalId"`
	}] `cmd:"" help:"Get a goal by ID" tool:"GetGoal" summary:"get goal"`
	Create Tool[struct {
		PlanID string `arg:"" help:"Plan ID" json:"planId" preview:"planId"`
		Title  string `arg:"" help:"Goal title" json:"title" preview:"title"`
	}] `cmd:"" help:"Create a goal" tool:"CreateGoal" action:"planner.create-goal" summary:"create goal {title:q} in plan {planId}" done:"Goal created"`
	Update Tool[struct {
		ID    string   `arg:"" help:"Goal ID" json:"goalId" preview:"goalId"`
		Title NonEmpty `help:"New title" json:"title,omitempty"`
	}] `cmd:"" help:"Update a goal" tool:"UpdateGoal" action:"planner.update-goal" summary:"update goal {goalId}" update:"" done:"Goal updated"`
}
