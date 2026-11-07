/** Missing state keeps older responses and administrative group data compatible. */
export function groupAccessOption(group: { user_whitelist_allowed?: boolean }, t: (key: string) => string) {
  const disabled = group.user_whitelist_allowed === false
  return {
    disabled,
    disabledReason: disabled ? t('common.groupUnauthorizedHint') : undefined,
    disabledLabel: disabled ? t('common.groupUnauthorized') : undefined
  }
}
