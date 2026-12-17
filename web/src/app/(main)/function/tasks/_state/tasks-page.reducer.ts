import {
  createPagination,
  isPaginationAction,
  type Pagination,
  type PaginationAction,
  paginationReducer,
} from "@/lib/reducers/pagination";
import {
  createRequests,
  isRequestAction,
  type RequestAction,
  type Requests,
  requestReducer,
} from "@/lib/reducers/request";
import { isSelectionAction, type SelectionAction, selectionReducer } from "@/lib/reducers/selection";
import { mergePatch, setSlice } from "@/lib/reducers/slice";
import type { Project, Task, TaskCategory, TaskStatus } from "@/lib/types";

export type TaskStatusFilter = TaskStatus | "all";

export type TasksFilters = {
  query: string;
  status: TaskStatusFilter;
  /** "all", the uncategorized sentinel, or a category ID as a string. */
  category: string;
  /** "all", or a project ID as a string. */
  project: string;
  /** Set once the saved status/category/project filters were read from localStorage. */
  hydrated: boolean;
};

export type TasksCategories = {
  items: TaskCategory[];
  loaded: boolean;
};

export type TasksBulkRequest = "pause" | "resume" | "moveCategory";

export type TasksPageState = {
  tasks: Task[];
  categories: TasksCategories;
  /** Every project, for the project filter's names. */
  projects: Project[];
  /** Set once the projects were read; until then a saved project filter waits for the list. */
  projectsLoaded: boolean;
  filters: TasksFilters;
  /** One-based, client-side pager over the filtered list. */
  pagination: Pagination;
  /** Unix seconds, ticked every second while a task is running. */
  nowSec: number;
  /** Multi-select survives paging/filter changes and only shrinks when a task disappears. */
  selectedIds: Set<string>;
  bulk: Requests<TasksBulkRequest>;
};

export type TasksPageAction =
  | PaginationAction
  | SelectionAction<string>
  | RequestAction<TasksBulkRequest>
  | { type: "tasksLoaded"; tasks: Task[] }
  | { type: "taskCategoryMoved"; taskID: string; category: TaskCategory | null }
  | { type: "categoriesLoaded"; categories: TaskCategory[] }
  | { type: "projectsLoaded"; projects: Project[] }
  | { type: "filtersChanged"; patch: Partial<TasksFilters> }
  | { type: "filtersHydrated"; status?: TaskStatusFilter; category?: string; project?: string }
  | { type: "clockTicked"; nowSec: number }
  | { type: "taskSelectionToggled"; id: string; checked: boolean }
  | { type: "pageSelectionToggled"; ids: string[]; checked: boolean }
  | { type: "tasksDeselected"; ids: string[] };

export function initTasksPageState(nowSec: number): TasksPageState {
  return {
    tasks: [],
    categories: { items: [], loaded: false },
    projects: [],
    projectsLoaded: false,
    filters: { query: "", status: "all", category: "all", project: "all", hydrated: false },
    pagination: createPagination(20, 1),
    nowSec,
    selectedIds: new Set(),
    bulk: createRequests(["pause", "resume", "moveCategory"]),
  };
}

export function bulkControlling(bulk: Requests<TasksBulkRequest>): "pause" | "resume" | null {
  if (bulk.pause.pending) return "pause";
  if (bulk.resume.pending) return "resume";
  return null;
}

export function moveTaskCategory(tasks: Task[], taskID: string, category: TaskCategory | null): Task[] {
  return tasks.map((task) =>
    task.id === taskID ? { ...task, category_id: category?.id, category_name: category?.name } : task,
  );
}

function withSelection(state: TasksPageState, action: SelectionAction<string>): TasksPageState {
  return setSlice(state, "selectedIds", selectionReducer(state.selectedIds, action));
}

function withTasks(state: TasksPageState, tasks: Task[]): TasksPageState {
  return withSelection({ ...state, tasks }, { type: "selection/pruned", keep: tasks.map((task) => task.id) });
}

/**
 * settleProjectFilter returns the filter to every project when it names one the list does not hold: a
 * project deleted elsewhere matches no task and leaves the filter's control blank.
 */
function settleProjectFilter(filters: TasksFilters, projects: Project[]): TasksFilters {
  if (filters.project === "all" || projects.some((project) => String(project.id) === filters.project)) {
    return filters;
  }
  return { ...filters, project: "all" };
}

export function tasksPageReducer(state: TasksPageState, action: TasksPageAction): TasksPageState {
  if (isPaginationAction(action)) return setSlice(state, "pagination", paginationReducer(state.pagination, action));
  if (isSelectionAction<string>(action)) return withSelection(state, action);
  if (isRequestAction<TasksBulkRequest>(action)) return setSlice(state, "bulk", requestReducer(state.bulk, action));
  switch (action.type) {
    case "tasksLoaded":
      return withTasks(state, action.tasks);
    case "taskCategoryMoved":
      return withTasks(state, moveTaskCategory(state.tasks, action.taskID, action.category));
    case "categoriesLoaded":
      return { ...state, categories: { items: action.categories, loaded: true } };
    case "projectsLoaded":
      return {
        ...state,
        projects: action.projects,
        projectsLoaded: true,
        filters: settleProjectFilter(state.filters, action.projects),
      };
    case "filtersChanged":
      return setSlice(state, "filters", mergePatch(state.filters, action.patch));
    case "filtersHydrated": {
      const filters: TasksFilters = {
        ...state.filters,
        status: action.status ?? state.filters.status,
        category: action.category ?? state.filters.category,
        project: action.project ?? state.filters.project,
        hydrated: true,
      };
      // A saved project filter waits for the list when the list is still on its way.
      return { ...state, filters: state.projectsLoaded ? settleProjectFilter(filters, state.projects) : filters };
    }
    case "clockTicked":
      if (action.nowSec === state.nowSec) return state;
      return { ...state, nowSec: action.nowSec };
    case "taskSelectionToggled":
      return withSelection(state, { type: "selection/changed", ids: [action.id], selected: action.checked });
    case "pageSelectionToggled":
      return withSelection(state, { type: "selection/changed", ids: action.ids, selected: action.checked });
    case "tasksDeselected":
      return withSelection(state, { type: "selection/changed", ids: action.ids, selected: false });
  }
}
