*** Settings ***
Documentation   Covers https://vitagroup-ag.atlassian.net/browse/CDR-2686
...         - Test that a composition that matches one side of an OR is returned when
...         the other side of the OR references a node that the composition does not contain.
...         - *Postcondition:* Delete EHR using ADMIN endpoint. It is deleting compositions linked to EHR.
Resource        ../../../_resources/keywords/aql_keywords.robot
Suite Setup     Set Library Search Order For Tests
Test Setup      Precondition
Test Teardown   Admin Delete EHR For AQL


*** Test Cases ***
Test1
    [Documentation]     Expect 1 result item in rows array with full compo uuid
    ${query1}    Set Variable    SELECT c/uid/value FROM EHR e CONTAINS COMPOSITION c WHERE e/ehr_id/value = '${ehr_id}' AND c/content[openEHR-EHR-OBSERVATION.blood_pressure.v2]/data[at0001]/events[at0006]/data[at0003]/items[at0004]/value/magnitude = 107.0
    Set AQL And Execute Ad Hoc Query        ${query1}
    Length Should Be    ${resp_body['rows']}     1
    Should Contain      ${resp_body['rows'][0][0]}    ${composition_short_uid}
    Should Contain      ${resp_body['rows'][0][0]}    ::1

Test2
    [Documentation]     query1 + OR condition on items[at1006], which the composition does not contain
    ...                 Expect 1 result item in rows array with full compo uuid
    ...                 - The first condition matches; the second one cannot match and must not remove the composition
    ${query2}    Set Variable    SELECT c/uid/value FROM EHR e CONTAINS COMPOSITION c WHERE e/ehr_id/value = '${ehr_id}' AND (c/content[openEHR-EHR-OBSERVATION.blood_pressure.v2]/data[at0001]/events[at0006]/data[at0003]/items[at0004]/value/magnitude = 107.0 OR c/content[openEHR-EHR-OBSERVATION.blood_pressure.v2]/data[at0001]/events[at0006]/data[at0003]/items[at1006]/value/magnitude = 1.0)
    Set AQL And Execute Ad Hoc Query        ${query2}
    Length Should Be    ${resp_body['rows']}     1
    Should Contain      ${resp_body['rows'][0][0]}    ${composition_short_uid}
    Should Contain      ${resp_body['rows'][0][0]}    ::1



*** Keywords ***
Precondition
    Upload OPT For AQL      bloodPressure.v2.2.0.opt
    Create EHR For AQL
    Commit Composition For AQL      bloodPressure-composition.json
    Set Test Variable       ${compo_id}     ${composition_short_uid}