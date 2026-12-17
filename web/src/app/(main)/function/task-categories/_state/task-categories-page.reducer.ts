import {
  type CategoryInitDraft,
  categoryInitDraft,
  categoryInitPayload,
  emptyCategoryInitDraft,
} from "@/components/_state/category-init";
import type { TaskCategory, TaskCategoryInput } from "@/lib/types";

// The form of the category dialog: the name, and a draft of the initialization info.
export type CategoryForm = {
  name: string;
  init: CategoryInitDraft;
};

export type CategoryDialog = {
  open: boolean;
  // null for a category that is being created.
  editingId: number | null;
};

export type TaskCategoriesPageState = {
  dialog: CategoryDialog;
  form: CategoryForm;
  search: string;
};

export type TaskCategoriesPageAction =
  | { type: "dialogOpened"; category?: TaskCategory }
  | { type: "dialogClosed" }
  | { type: "formChanged"; patch: Partial<CategoryForm> }
  | { type: "searchChanged"; search: string };

export const initialTaskCategoriesPageState: TaskCategoriesPageState = {
  dialog: { open: false, editingId: null },
  form: { name: "", init: emptyCategoryInitDraft() },
  search: "",
};

/** categoryForm is the form of one category: a new one, or an existing one with its initialization info. */
export function categoryForm(category?: TaskCategory): CategoryForm {
  return { name: category?.name ?? "", init: category ? categoryInitDraft(category) : emptyCategoryInitDraft() };
}

/** categoryPayload is what the API takes for the form. Editing sends every key, so the stored info is replaced. */
export function categoryPayload(form: CategoryForm): TaskCategoryInput {
  return { name: form.name.trim(), ...categoryInitPayload(form.init) };
}

/** filterCategories keeps the categories whose name, description or goal contains the search. */
export function filterCategories(categories: TaskCategory[], search: string): TaskCategory[] {
  const needle = search.trim().toLowerCase();
  if (!needle) return categories;
  return categories.filter((category) =>
    [category.name, category.description ?? "", category.goal ?? ""].some((text) =>
      text.toLowerCase().includes(needle),
    ),
  );
}

export function taskCategoriesPageReducer(
  state: TaskCategoriesPageState,
  action: TaskCategoriesPageAction,
): TaskCategoriesPageState {
  switch (action.type) {
    case "dialogOpened":
      return {
        ...state,
        dialog: { open: true, editingId: action.category?.id ?? null },
        form: categoryForm(action.category),
      };
    case "dialogClosed":
      if (!state.dialog.open) return state;
      return { ...state, dialog: { open: false, editingId: null } };
    case "formChanged":
      return { ...state, form: { ...state.form, ...action.patch } };
    case "searchChanged":
      if (action.search === state.search) return state;
      return { ...state, search: action.search };
  }
}
