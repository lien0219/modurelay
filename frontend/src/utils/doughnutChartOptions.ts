/** Use one separator between visible sectors; a single sector stays continuous. */
export function doughnutDatasetOptions(values: readonly number[]) {
  return {
    borderWidth: 0,
    spacing: values.filter(value => Number.isFinite(value) && value > 0).length > 1 ? 1 : 0,
    hoverOffset: 5,
  }
}

/** Leave a clear pixel beyond the hover offset so arcs stay inside the canvas. */
export function doughnutLayoutOptions() {
  return { layout: { padding: 6 } }
}
