import {
  ChangeDetectionStrategy,
  Component,
  EventEmitter,
  Output,
  input,
} from '@angular/core';
import {
  IonButton,
  IonButtons,
  IonIcon,
  IonItem,
  IonItemGroup,
  IonLabel,
  IonSpinner,
} from '@ionic/angular';
import { IContactWithBriefAndSpace } from '@sneat/extension-contactus-contract';
import { WithSpaceInput } from '@sneat/space-services';
import { ClassName } from '@sneat/ui';
import { MembersListComponent } from '../members-list';
import { MemberGroup } from './member-group';

@Component({
  selector: 'sneat-members-by-role',
  templateUrl: './members-by-role.component.html',
  imports: [
    MembersListComponent,
    IonItemGroup,
    IonLabel,
    IonButtons,
    IonButton,
    IonIcon,
    IonItem,
    IonSpinner,
  ],
  providers: [{ provide: ClassName, useValue: 'MembersByRoleComponent' }],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class MembersByRoleComponent extends WithSpaceInput {
  public readonly memberGroups = input.required<
    readonly MemberGroup[] | undefined
  >();
  @Output() public readonly addMember = new EventEmitter<MemberGroup>();

  public contactsByMember: Record<
    string,
    readonly IContactWithBriefAndSpace[]
  > = {};
}
