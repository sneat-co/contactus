import { Component, inject, ChangeDetectionStrategy } from '@angular/core';
import {
  IonBackButton,
  IonButtons,
  IonContent,
  IonHeader,
  IonTitle,
  IonToolbar,
} from '@ionic/angular';
import { ContactService } from '../../../services';
import { MemberBasePage } from '../member-base-page';

@Component({
  selector: 'sneat-member-assets',
  templateUrl: './member-assets-page-components.component.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    IonHeader,
    IonToolbar,
    IonButtons,
    IonBackButton,
    IonTitle,
    IonContent,
  ],
})
export class MemberAssetsPageComponent extends MemberBasePage {
  constructor() {
    super(inject(ContactService));
  }
}
