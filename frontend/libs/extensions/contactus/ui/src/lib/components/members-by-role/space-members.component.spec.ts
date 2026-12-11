import { CUSTOM_ELEMENTS_SCHEMA } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { ErrorLogger } from '@sneat/core';
import { IContactusSpaceDbo } from '@sneat/extension-contactus-contract';
import { SpaceNavService } from '@sneat/space-services';
import { MemberGroup } from './member-group';
import { SpaceMembersComponent } from './space-members.component';

describe('SpaceMembersComponent', () => {
  const space = { id: 'acme', type: 'company' };

  function create(dbo?: IContactusSpaceDbo | null) {
    TestBed.configureTestingModule({
      imports: [SpaceMembersComponent],
      providers: [
        {
          provide: ErrorLogger,
          useValue: { logError: vi.fn(), logErrorHandler: () => vi.fn() },
        },
        { provide: SpaceNavService, useValue: {} },
      ],
      schemas: [CUSTOM_ELEMENTS_SCHEMA],
    }).overrideComponent(SpaceMembersComponent, {
      set: { imports: [], template: '' },
    });
    const fixture = TestBed.createComponent(SpaceMembersComponent);
    fixture.componentRef.setInput('$space', space);
    if (dbo !== undefined) {
      fixture.componentRef.setInput('contactusSpaceDbo', dbo);
    }
    fixture.detectChanges();
    const groups = (
      fixture.componentInstance as unknown as {
        $memberGroups(): readonly MemberGroup[];
      }
    ).$memberGroups();
    return { fixture, groups };
  }

  it('shows one loading Members group until the contactus record arrives', () => {
    const { groups } = create();
    expect(groups).toHaveLength(1);
    expect(groups[0].plural).toBe('Members');
    expect(groups[0].contacts).toBeUndefined();
  });

  it('lists only contacts with the member role, sorted by title', () => {
    const { groups } = create({
      contacts: {
        zed: { type: 'person', title: 'Zed', roles: ['member'] },
        bob: { type: 'person', title: 'bob', roles: ['member', 'creator'] },
        supplier: { type: 'company', title: 'Supplier', roles: ['supplier'] },
      },
    } as unknown as IContactusSpaceDbo);
    expect(groups[0].contacts?.map((c) => c.id)).toEqual(['bob', 'zed']);
    expect(groups[0].contacts?.[0].space).toEqual(space);
  });

  it('sorts people by the name shown, as their briefs have names, no title', () => {
    const { groups } = create({
      contacts: {
        m1: { type: 'person', names: { firstName: 'Zoe' }, roles: ['member'] },
        m2: { type: 'person', names: { firstName: 'Adam' }, roles: ['member'] },
      },
    } as unknown as IContactusSpaceDbo);
    expect(groups[0].contacts?.map((c) => c.id)).toEqual(['m2', 'm1']);
  });

  it('shows an empty Members group for a space without a contactus record', () => {
    const { groups } = create(null);
    expect(groups[0].contacts).toEqual([]);
  });
});
