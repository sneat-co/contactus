import {
  ChangeDetectionStrategy,
  Component,
  computed,
  input,
  output,
} from '@angular/core';
import {
  addSpace,
  contactTitle,
  IContactusSpaceDbo,
  MemberGroupTypeOther,
} from '@sneat/extension-contactus-contract';
import { zipMapBriefsWithIDs } from '@sneat/space-models';
import { WithSpaceInput } from '@sneat/space-services';
import { ClassName } from '@sneat/ui';
import { MemberGroup } from './member-group';
import { MembersByRoleComponent } from './members-by-role.component';

/**
 * Members of a space that has no family-style groups (a company, a team,
 * ...): one "Members" group of the space's contacts that have the `member`
 * role, sorted by title. Family spaces use `sneat-family-members`.
 */
@Component({
  selector: 'sneat-space-members',
  template: `
    <sneat-members-by-role
      [$space]="$space()"
      [memberGroups]="$memberGroups()"
      (addMember)="addMember.emit()"
    />
  `,
  imports: [MembersByRoleComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [{ provide: ClassName, useValue: 'SpaceMembersComponent' }],
})
export class SpaceMembersComponent extends WithSpaceInput {
  /** The space's contactus record; `undefined` while it loads. */
  public readonly contactusSpaceDbo = input<IContactusSpaceDbo | null>();

  public readonly addMember = output<void>();

  protected readonly $memberGroups = computed<readonly MemberGroup[]>(() => {
    const space = this.$space();
    const dbo = this.contactusSpaceDbo();
    const contacts =
      dbo === undefined || !space
        ? undefined
        : zipMapBriefsWithIDs(dbo?.contacts)
            .filter((c) => c.brief?.roles?.includes('member'))
            // By the name the list shows (a person's brief has names, no title).
            .sort((a, b) =>
              contactTitle(a).localeCompare(contactTitle(b), undefined, {
                sensitivity: 'base',
              }),
            )
            .map(addSpace(space));
    return [
      {
        id: MemberGroupTypeOther,
        role: 'member',
        emoji: '👥',
        plural: 'Members',
        addLabel: 'Add member',
        contacts,
      },
    ];
  });
}
