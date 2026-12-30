// Match the profile API’s person-name formatting after removing platform handles.
export function profileDisplayName({
  firstName = '',
  lastName = '',
  nickname = '',
  fullName = '',
}: {
  readonly firstName?: string;
  readonly lastName?: string;
  readonly nickname?: string;
  readonly fullName?: string;
}): string {
  if (fullName) {
    return fullName;
  }
  if (!nickname || (!firstName && !lastName)) {
    return [firstName, lastName].filter(Boolean).join(' ') || nickname;
  }
  return lastName && !firstName
    ? `${lastName} (${nickname})`
    : [firstName, `(${nickname})`, lastName].filter(Boolean).join(' ');
}
