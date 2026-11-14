export function supportsGroupOpenAIFast(platform: string): boolean {
  return platform === "openai" || platform === "composite";
}

export function normalizeGroupOpenAIFast(
  platform: string,
  enabled: boolean,
): boolean {
  return supportsGroupOpenAIFast(platform) && enabled;
}

export function setGroupFastBilling(
  form: { force_openai_fast_billing: boolean; free_openai_fast: boolean },
  field: "force_openai_fast_billing" | "free_openai_fast",
  enabled: boolean,
): void {
  form[field] = enabled;
  if (enabled) {
    const other =
      field === "force_openai_fast_billing"
        ? "free_openai_fast"
        : "force_openai_fast_billing";
    form[other] = false;
  }
}
