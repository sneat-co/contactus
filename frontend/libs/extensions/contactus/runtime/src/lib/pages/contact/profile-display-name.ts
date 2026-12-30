// Match the profile API’s person-name formatting after removing platform handles.
export function profileDisplayName({
  firstName = '',
  lastName = '',
  middleName = '',
  nickname = '',
  fullName = '',
}: {
  readonly firstName?: string;
  readonly lastName?: string;
  readonly middleName?: string;
  readonly nickname?: string;
  readonly fullName?: string;
}): string {
  if (fullName) {
    return fullName;
  }
  const trailingNames = [middleName, lastName].filter(Boolean).join(' ');
  if (!nickname || (!firstName && !trailingNames)) {
    return [firstName, trailingNames].filter(Boolean).join(' ') || nickname;
  }
  return trailingNames && !firstName
    ? `${trailingNames} (${nickname})`
    : [firstName, `(${nickname})`, trailingNames].filter(Boolean).join(' ');
}
