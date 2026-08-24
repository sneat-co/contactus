import { Component, inject, ChangeDetectionStrategy } from '@angular/core';
import {
  IonBackButton,
  IonButtons,
  IonContent,
  IonHeader,
  IonLabel,
  IonSegment,
  IonSegmentButton,
  IonTitle,
  IonToolbar,
} from '@ionic/angular';
import { ContactService } from '../../../services';
import { MemberBasePage } from '../member-base-page';

@Component({
  selector: 'sneat-member-contacts',
  templateUrl: './member-contacts-page.component.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    IonHeader,
    IonToolbar,
    IonButtons,
    IonBackButton,
    IonTitle,
    IonContent,
    IonSegment,
    IonSegmentButton,
    IonLabel,
  ],
})
export class MemberContactsPageComponent extends MemberBasePage {
  public override segment: 'friends' | 'other' = 'friends';

  constructor() {
    super(inject(ContactService));
  }
}
