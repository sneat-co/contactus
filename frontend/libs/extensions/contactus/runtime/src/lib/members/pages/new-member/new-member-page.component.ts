import {
  Component,
  computed,
  effect,
  signal,
  ChangeDetectionStrategy,
} from '@angular/core';
import {
  IonBackButton,
  IonButtons,
  IonContent,
  IonHeader,
  IonSegment,
  IonSegmentButton,
  IonTitle,
  IonToolbar,
} from '@ionic/angular';
import { ContactusServicesModule } from '../../../services';
import { NewPetFormComponent } from '@sneat/extension-contactus-ui';
import {
  ContactType,
  NewContactBaseDboAndSpaceRef,
  RoleSpaceMember,
} from '@sneat/extension-contactus-contract';
import { AgeGroupID } from '@sneat/core';
import { SpacePageBaseComponent } from '@sneat/space-components';
import { SpaceServiceModule } from '@sneat/space-services';
import { NewMemberFormComponent } from './new-member-form.component';
import { ClassName } from '@sneat/ui';

@Component({
  imports: [
    ContactusServicesModule,
    NewMemberFormComponent,
    SpaceServiceModule,
    IonContent,
    IonSegment,
    IonSegmentButton,
    IonHeader,
    IonToolbar,
    IonButtons,
    IonBackButton,
    IonTitle,
    NewPetFormComponent,
  ],
  providers: [{ provide: ClassName, useValue: 'NewMemberPageComponent' }],
  selector: 'sneat-new-member-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './new-member-page.component.html',
})
export class NewMemberPageComponent extends SpacePageBaseComponent {
  // @ViewChild('nameInput', { static: false }) nameInput?: IonInput;

  protected onContactTypeChanged(event: CustomEvent): void {
    this.$contact.update((contact) => ({
      ...contact,
      dbo: {
        ...contact.dbo,
        type: event.detail.value as ContactType,
      },
    }));
  }

  protected readonly $contact = signal<NewContactBaseDboAndSpaceRef>({
    space: { id: '' },
    dbo: {
      type: 'person',
      gender: 'unknown', // Undefined would indicate "loading" and gender form would be disabled.
      roles: [RoleSpaceMember],
    },
  });

  protected readonly $contactType = computed(() => this.$contact().dbo?.type);

  public constructor() {
    super();
    this.$defaultBackUrlSpacePath.set('members');
    effect(() => {
      const space = this.$spaceRef();
      this.$contact.update((contact) => ({
        ...contact,
        space: space || { id: '' },
      }));
    });
    this.route.queryParams.subscribe((params) => {
      const group = params['group'];
      const setContactTypeAndAgeGroup = (
        contact: NewContactBaseDboAndSpaceRef,
        contactType: ContactType,
        ageGroup?: AgeGroupID,
      ) => ({
        ...contact,
        dbo: {
          ...contact.dbo,
          type: contactType,
          ageGroup,
        },
      });
      switch (group) {
        case 'adults':
          this.$contact.update((contact) =>
            setContactTypeAndAgeGroup(contact, 'person', 'adult'),
          );
          break;
        case 'kids':
          this.$contact.update((contact) =>
            setContactTypeAndAgeGroup(contact, 'person', 'child'),
          );
          break;
        case 'pets':
          this.$contact.update((contact) =>
            setContactTypeAndAgeGroup(contact, 'animal'),
          );
          break;
        default:
          this.$contact.update((contact) =>
            setContactTypeAndAgeGroup(contact, 'person'),
          );
          break;
      }
      const roles = params['roles'] || '';
      if (roles) {
        this.$contact.update((contact) => ({
          ...contact,
          dbo: {
            ...contact.dbo,
            roles: roles.split(',').map((s: string) => s.trim()),
          },
        }));
      }
    });
  }
}
